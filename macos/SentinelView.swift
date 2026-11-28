import AppKit
import Foundation
import SwiftUI

struct SentinelReport: Decodable {
    struct Headline: Decodable {
        let title, source, publishedAt: String
        let url: String?
        var link: URL? {
            guard let url, let target = URL(string: url), target.scheme?.lowercased() == "https",
                  let host = target.host, !host.isEmpty, target.user == nil, target.password == nil else { return nil }
            return target
        }
    }
    struct FearReading: Decodable {
        let level, percentile1Y: Double?
        let date, publishedAt, rating, ratingZh, source: String?
    }
    struct FearIndices: Decodable {
        let vix, cnnFearGreed: FearReading
    }
    struct Dimension: Decodable { let score: Double?; let summary: String }
    struct News: Decodable { let adjustment: Double; let fedTone, pricedInAssessment: String }
    struct Breakdown: Decodable {
        let panicAndBreadth, fedAndLiquidity, systemicCreditRisk: Dimension
        let newsAndCatalysts: News
    }
    let asOfDate, strategyStyle, confidence, analysisMode: String
    let marketTemperature: Int
    let quantBaseScore: Int?
    let spxCloseDate, ndxCloseDate: String?
    let temperatureDeltaVsPrev: Int?
    let coverageRatio, suggestedDcaMultiplier: Double
    let actionSignal, indexPreference, indexPreferenceRationale, executiveSummary: String
    let actionLabelZh: String?
    let dimensionBreakdown: Breakdown
    let fearIndices: FearIndices?
    let headlines48H: [Headline]?
    let riskDataThrottleApplied, creditDataMissing: Bool?
    let riskDataWarning: String?
    let keyDrivers, guardrailLog, upcomingEventRisks, invalidationTriggers, missingDataWarnings: [String]

    private static let modelFailurePrefix = "LLM 已降级为纯量化报告："
    var usedAI: Bool { analysisMode == "llm" }
    var modelFailure: String? {
        missingDataWarnings.first { $0.hasPrefix(Self.modelFailurePrefix) }
            .map { String($0.dropFirst(Self.modelFailurePrefix.count)) }
    }
    var dataWarnings: [String] {
        missingDataWarnings.filter { !$0.hasPrefix(Self.modelFailurePrefix) }
    }

    static func decode(_ data: Data) throws -> Self {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(Self.self, from: data)
    }
}

@MainActor
enum SentinelHelper {
    static func output(_ args: [String], input: Data? = nil, onProcess: ((Process) -> Void)? = nil) async throws -> Data {
        try Task.checkCancellation()
        let process = Process()
        let output = Pipe(), diagnostics = Pipe()
        process.executableURL = SamuelHelper.url
        process.arguments = ["sentinel"] + args
        let incoming = input == nil ? nil : Pipe()
        process.standardInput = incoming?.fileHandleForReading ?? FileHandle.nullDevice
        process.standardOutput = output
        process.standardError = diagnostics
        // Buffer the exit status even if the helper exits before both pipes finish draining.
        let exit = AsyncStream<Int32>(bufferingPolicy: .bufferingNewest(1)) { completion in
            process.terminationHandler = { child in
                completion.yield(child.terminationStatus)
                completion.finish()
            }
        }
        try process.run()
        onProcess?(process)

        // Both pipes drain independently of the main actor and of one another.
        return try await Task.detached(priority: .userInitiated) {
            let errors = Task.detached { diagnostics.fileHandleForReading.readDataToEndOfFile() }
            if let incoming, let input {
                do { try incoming.fileHandleForWriting.write(contentsOf: input) }
                catch { try? incoming.fileHandleForWriting.close(); throw error }
                try incoming.fileHandleForWriting.close()
            }
            let data = output.fileHandleForReading.readDataToEndOfFile()
            let log = await errors.value
            var exitStatus = exit.makeAsyncIterator()
            guard let status = await exitStatus.next() else { throw CancellationError() }
            if status != 0 {
                let message = String(decoding: log, as: UTF8.self)
                throw NSError(domain: "SamuelData", code: Int(status),
                              userInfo: [NSLocalizedDescriptionKey: message.isEmpty ? "SamuelData exited (\(status))" : message])
            }
            return data
        }.value
    }
}

@MainActor
final class SentinelStore: ObservableObject {
    enum Operation { case daily, ai, calibration }
    enum Failure { case modelNotConfigured, terminalUnavailable, helper(String) }

    @Published var style = "left_dca"
    @Published var force = false
    @Published private(set) var operation: Operation?
    @Published private(set) var cancelling = false
    @Published private(set) var report: SentinelReport?
    @Published private(set) var calibration = ""
    @Published private(set) var failure: Failure?
    @Published private(set) var aiModel: String?
    @Published private(set) var cliTrace: SentinelCLITrace?

    var busy: Bool { operation != nil }

    private var loadedStyle: String?
    private var loadingLatest: Task<Void, Never>?
    private var runningTask: Task<Void, Never>?
    private var runningProcess: Process?

    func loadLatest() {
        guard !busy, loadedStyle != style else { return }
        let target = style
        loadingLatest?.cancel()
        loadingLatest = Task {
            guard let data = try? await SentinelHelper.output(["latest", "--style", target, "--json"]) else { return }
            guard !Task.isCancelled, target == style, !busy else { return }
            loadedStyle = target
            aiModel = nil
            failure = nil
            let trimmed = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty {
                if report?.strategyStyle != target { report = nil }
                return
            }
            if let decoded = try? SentinelReport.decode(data) {
                report = decoded
                calibration = ""
            }
        }
    }

    func start(_ operation: Operation, refresh: Bool = false) {
        guard !busy else { return }
        loadingLatest?.cancel()
        cliTrace?.discard()
        cliTrace = nil
        self.operation = operation
        failure = nil
        let previousModel = aiModel
        aiModel = nil
        let target = style
        var args = operation == .calibration ? ["calibrate"] : ["run", "--style", target, "--json"]
        if force || refresh { args.append("--force-refresh") }
        runningTask = Task { [weak self] in
            guard let self else { return }
            var traceEnd: String?
            defer {
                if Task.isCancelled {
                    self.aiModel = previousModel
                    traceEnd = "研判已取消 / Analysis canceled"
                }
                self.cliTrace?.finish(traceEnd)
                self.runningTask = nil
                self.operation = nil
                self.cancelling = false
            }
            do {
                if operation != .calibration {
                    let settings = try await self.runHelper(["settings", "get"])
                    let preferences = try JSONDecoder().decode(SentinelSettingsView.Values.self, from: settings)
                    if operation == .ai {
                        guard let model = preferences.modelLabel else {
                            self.failure = .modelNotConfigured
                            return
                        }
                        self.aiModel = model
                    }
                    if preferences.backend != "api", let label = preferences.modelLabel,
                       let trace = try? SentinelCLITrace(label: label) {
                        self.cliTrace = trace
                        args.append(contentsOf: ["--progress-file", trace.output.path])
                    }
                }
                let data = try await self.runHelper(args)
                if operation == .calibration {
                    self.calibration = String(decoding: data, as: UTF8.self)
                    self.report = nil
                    self.loadedStyle = nil
                } else {
                    self.report = try SentinelReport.decode(data)
                    self.calibration = ""
                    self.loadedStyle = target
                }
            } catch {
                if !Task.isCancelled {
                    traceEnd = "研判未完成，请查看 Samuel / Analysis did not finish"
                    self.failure = .helper(error.localizedDescription.trimmingCharacters(in: .whitespacesAndNewlines))
                }
            }
        }
    }

    private func runHelper(_ args: [String]) async throws -> Data {
        defer { runningProcess = nil }
        let data = try await SentinelHelper.output(args) { self.runningProcess = $0 }
        try Task.checkCancellation()
        return data
    }

    func stop() {
        guard let runningTask, !cancelling else { return }
        cancelling = true
        runningTask.cancel()
        if let proc = runningProcess, proc.isRunning { proc.terminate() }
    }

    func openCLI() {
        guard let command = cliTrace?.command else { return }
        let workspace = NSWorkspace.shared
        guard let terminal = workspace.urlForApplication(withBundleIdentifier: "com.apple.Terminal") else {
            failure = .terminalUnavailable
            return
        }
        workspace.open([command], withApplicationAt: terminal, configuration: .init()) { [weak self] _, error in
            guard error != nil else { return }
            Task { @MainActor [weak self] in
                guard self?.cliTrace?.command == command else { return }
                self?.failure = .terminalUnavailable
            }
        }
    }

    func shutdown() {
        stop()
        cliTrace?.discard()
        cliTrace = nil
    }
}

@MainActor
struct SentinelView: View {
    @ObservedObject var store: SentinelStore
    let english: Bool
    let settingsRevision: Int
    let openSettings: () -> Void
    let back: () -> Void

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Button(action: back) { Image(systemName: "chevron.backward") }
                    .accessibilityLabel(tr("返回行情", "Back to quotes"))
                Text(tr("美股宏观情绪与择时", "US Market Macro Sentinel")).font(.headline)
                Spacer()
                Button { store.start(.ai) } label: {
                    Label(tr("AI 分析与计算", "AI Analysis"), systemImage: "sparkles")
                }
                .controlSize(.small)
                .help(tr("使用已配置的模型分析宏观数据并重算风险温度", "Analyze macro data with your configured model and recalculate risk temperature"))
                .accessibilityIdentifier("sentinel.aiAnalysis")
                .disabled(store.busy)
                Button(action: openSettings) { Image(systemName: "gearshape") }
                    .help(tr("数据与模型设置", "Data and model settings")).disabled(store.busy)
            }
            Picker(tr("策略", "Strategy"), selection: $store.style) {
                Text(tr("左侧分批定投", "Contrarian DCA")).tag("left_dca")
                Text(tr("右侧反转确认", "Reversal confirmation")).tag("right_confirm")
            }
            .pickerStyle(.segmented).disabled(store.busy)
            HStack {
                Button(tr("运行今日研判", "Run analysis")) { store.start(.daily) }
                    .buttonStyle(.borderedProminent)
                Button(tr("回填与胜率", "Calibrate")) { store.start(.calibration) }
                Toggle(tr("强制刷新", "Force refresh"), isOn: $store.force).toggleStyle(.checkbox)
            }
            .disabled(store.busy)
            if store.busy || store.cliTrace != nil {
                HStack(spacing: 8) {
                    if let operation = store.operation {
                        ProgressView().controlSize(.small)
                        Text(store.cancelling ? tr("正在取消…", "Canceling…") : progressText(operation))
                            .font(.callout).foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 0)
                    if store.cliTrace != nil {
                        Button(tr("打开 CLI", "Open CLI"), action: store.openCLI)
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .fixedSize(horizontal: true, vertical: false)
                            .accessibilityIdentifier("sentinel.openCLI")
                    }
                    if store.busy {
                        Button(tr("取消更新或者分析", "Cancel update or analysis"), action: store.stop)
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .fixedSize(horizontal: true, vertical: false)
                            .disabled(store.cancelling)
                            .accessibilityIdentifier("sentinel.cancelOperation")
                    }
                }
            }
            Divider()
            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    if store.busy && store.report != nil {
                        Text(tr("下方是上次结果", "Showing the previous result"))
                            .font(.caption).foregroundStyle(.secondary)
                    }
                    if let failure = store.failure { showFailure(failure) }
                    if !store.calibration.isEmpty { Text(store.calibration).monospacedDigit() }
                    if let r = store.report { details(r) }
                    if store.report == nil && store.calibration.isEmpty && store.failure == nil && !store.busy {
                        Text(tr("选择策略后运行，查看风险温度、定投倍率及其依据。", "Run a strategy to see the risk temperature, DCA multiplier and supporting data."))
                            .foregroundStyle(.secondary)
                    }
                }.frame(maxWidth: .infinity, alignment: .leading).textSelection(.enabled)
            }
        }
        .padding(16)
        .onAppear { store.loadLatest() }
        .onChange(of: store.style) { _ in store.loadLatest() }
        .onChange(of: settingsRevision) { _ in
            if store.report != nil && !store.busy { store.start(.daily, refresh: true) }
        }
    }

    private func progressText(_ operation: SentinelStore.Operation) -> String {
        switch operation {
        case .ai:
            if let model = store.aiModel {
                return tr("正在读取宏观数据并调用 \(model)…", "Reading macro data and calling \(model)…")
            }
            return tr("正在读取 AI 模型设置…", "Reading AI model settings…")
        case .daily:
            return tr("正在更新行情与宏观研判…", "Refreshing market data and analysis…")
        case .calibration:
            return tr("正在回填信号与计算胜率…", "Updating historical signals and win rates…")
        }
    }

    @ViewBuilder private func showFailure(_ failure: SentinelStore.Failure) -> some View {
        switch failure {
        case .modelNotConfigured:
            Label(tr("请先配置 CLI 或 API 模型。", "Configure a CLI or API model first."), systemImage: "exclamationmark.circle")
                .foregroundStyle(.orange)
            Button(tr("数据与模型设置", "Data and model settings"), action: openSettings)
        case .terminalUnavailable:
            Label(tr("无法打开终端查看 CLI 进度。", "Could not open Terminal for CLI progress."), systemImage: "exclamationmark.circle")
                .foregroundStyle(.orange)
        case .helper(let message):
            Label(message, systemImage: "exclamationmark.circle").foregroundStyle(.red)
        }
    }

    @ViewBuilder private func details(_ r: SentinelReport) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text("\(r.marketTemperature)/100").font(.largeTitle.bold()).monospacedDigit()
            if let delta = r.temperatureDeltaVsPrev { Text(String(format: "%+d", delta)).foregroundStyle(.secondary) }
            Spacer()
            Text(String(format: "%.2f×", r.suggestedDcaMultiplier)).font(.title2.bold())
            Text(r.indexPreference).font(.headline)
        }
        ProgressView(value: Double(r.marketTemperature), total: 100)
            .accessibilityLabel(tr("风险温度", "Risk temperature"))
        analysisStatus(r)
        if r.riskDataThrottleApplied == true, let warning = r.riskDataWarning {
            Label(tr(warning, r.creditDataMissing == true
                     ? "High-yield credit spreads are missing. Recession risk is unknown. Extra DCA is paused."
                     : "Indicator coverage is below 60%. Extra DCA is paused."), systemImage: "exclamationmark.triangle.fill")
                .font(.callout.weight(.semibold)).foregroundStyle(.orange)
        }
        if let indices = r.fearIndices { fearReadings(indices) }
        HStack {
            Text(english ? r.actionSignal.replacingOccurrences(of: "_", with: " ") : (r.actionLabelZh ?? r.actionSignal))
                .font(.callout.bold()).padding(.vertical, 3).padding(.horizontal, 8)
                .background(Color.accentColor.opacity(0.15), in: Capsule())
            Text(r.asOfDate).font(.callout)
            Text(r.strategyStyle == "right_confirm" ? tr("右侧确认", "Reversal") : tr("左侧定投", "Contrarian"))
                .font(.caption).foregroundStyle(.secondary)
        }
        let summaryText: String = {
            guard let warning = r.riskDataWarning else { return r.executiveSummary }
            return r.executiveSummary
                .replacingOccurrences(of: warning + "。", with: "")
                .replacingOccurrences(of: warning + "；", with: "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
        }()
        Text(summaryText)
        Text(r.indexPreferenceRationale)
        if r.spxCloseDate != nil || r.ndxCloseDate != nil {
            Text("\(tr("收盘日期", "Closing dates")) · SPX \(r.spxCloseDate ?? "—") · NDX \(r.ndxCloseDate ?? "—")")
                .font(.caption).foregroundStyle(.secondary)
        }
        Text("\(r.confidence) · \(String(format: "%.0f%%", r.coverageRatio * 100)) \(tr("指标覆盖", "coverage"))")
            .font(.caption).foregroundStyle(.secondary)
        Divider()
        dimension(tr("恐慌与广度", "Panic and breadth"), r.dimensionBreakdown.panicAndBreadth)
        dimension(tr("美联储与流动性", "Fed and liquidity"), r.dimensionBreakdown.fedAndLiquidity)
        if r.creditDataMissing == true {
            VStack(alignment: .leading, spacing: 3) {
                let suffix = r.dimensionBreakdown.systemicCreditRisk.score.map {
                    String(format: "  %.1f", $0) + tr("（仅含趋势项，缺信用利差）", " (trend only, credit spread missing)")
                } ?? tr("  —（缺信用数据）", "  — (credit data unavailable)")
                Text(tr("系统性信用", "Systemic credit") + suffix).font(.headline)
                Text(r.dimensionBreakdown.systemicCreditRisk.summary)
            }
        } else {
            dimension(tr("系统性信用", "Systemic credit"), r.dimensionBreakdown.systemicCreditRisk)
        }
        let news = r.dimensionBreakdown.newsAndCatalysts
        let tone = r.analysisMode == "quant_only" ? tr("鹰鸽立场未评估", "Fed tone not assessed") : news.fedTone
        Text("\(tr("消息与催化", "News and catalysts"))  \(String(format: "%+.1f", news.adjustment)) · \(tone)").font(.headline)
        Text(news.pricedInAssessment)
        if let headlines = r.headlines48H {
            DisclosureGroup(tr("近 48 小时宏观与美联储快讯", "Macro and Fed headlines · past 48h") + " (\(headlines.count))") {
                VStack(alignment: .leading, spacing: 6) {
                    if headlines.isEmpty { Text(tr("未取得此时段的快讯", "No headlines available for this period")).foregroundStyle(.secondary) }
                    ForEach(headlines.indices, id: \.self) { index in
                        SentinelHeadlineRow(headline: headlines[index], timestamp: Self.marketTime(headlines[index].publishedAt))
                    }
                }.frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        section(tr("风控覆写", "Guardrails"), r.guardrailLog)
        section(tr("事件风险", "Event risks"), r.upcomingEventRisks)
        section(tr("关键事实", "Key drivers"), r.keyDrivers)
        section(tr("失效条件", "Invalidation triggers"), r.invalidationTriggers)
        section(tr("缺失数据", "Missing data"), r.dataWarnings)
        if !r.dataWarnings.isEmpty {
            HStack {
                Button(tr("数据与模型设置", "Data and model settings"), action: openSettings)
                Button(tr("重新获取数据", "Refresh sources")) { store.start(.daily, refresh: true) }
            }.disabled(store.busy)
        }
    }

    private func analysisStatus(_ report: SentinelReport) -> some View {
        let backend = !store.busy && store.failure == nil ? store.aiModel : nil
        let status = report.usedAI ? tr("AI 分析完成", "AI analysis complete")
                                   : tr("AI 未完成 · 量化结果", "AI unavailable · Quant result")
        return VStack(alignment: .leading, spacing: 4) {
            Label(status + (backend.map { " · " + $0 } ?? ""),
                  systemImage: report.usedAI ? "checkmark.circle.fill" : "exclamationmark.circle")
                .font(.caption.weight(.semibold))
                .foregroundStyle(report.usedAI ? Color.accentColor : .orange)
            if let base = report.quantBaseScore {
                let adjustment = String(format: "%+.2f", report.dimensionBreakdown.newsAndCatalysts.adjustment)
                Text(tr("基础分 \(base) · 消息面 \(adjustment) · 风险温度 \(report.marketTemperature)",
                        "Base \(base) · News \(adjustment) · Risk temperature \(report.marketTemperature)"))
                    .font(.caption.monospacedDigit())
            }
            if !report.usedAI, let reason = report.modelFailure {
                Text(reason).font(.caption).foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(8)
        .background((report.usedAI ? Color.accentColor : .orange).opacity(0.09), in: RoundedRectangle(cornerRadius: 6))
    }

    private func fearReadings(_ indices: SentinelReport.FearIndices) -> some View {
        let vix = indices.vix, cnn = indices.cnnFearGreed
        var vixInfo: [String] = [], cnnInfo: [String] = []
        if let date = vix.date { vixInfo.append(tr("收盘 ", "Close ") + date) }
        if let rank = vix.percentile1Y {
            vixInfo.append(tr("一年分位 ", "1Y percentile ") + String(format: "%.0f%%", rank))
        }
        if let raw = cnn.publishedAt { cnnInfo.append(Self.marketTime(raw)) }
        if cnn.source == "CNN Business (public archive)" { cnnInfo.append(tr("公开存档", "Public archive")) }
        if let rating = cnn.rating {
            cnnInfo.insert(tr(cnn.ratingZh ?? rating, rating.capitalized), at: 0)
        }
        return VStack(alignment: .leading, spacing: 6) {
            fearRow(tr("VIX 恐慌指数", "Cboe VIX"), vix.level, tr(" 点", " pts"), vixInfo)
            fearRow(tr("CNN 恐惧与贪婪指数", "CNN Fear & Greed"), cnn.level, "/100", cnnInfo)
        }
    }

    private func fearRow(_ name: String, _ value: Double?, _ unit: String, _ info: [String]) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .firstTextBaseline) {
                Text(name).font(.callout)
                Spacer()
                if let value {
                    Text(String(format: "%.2f", value) + unit).font(.callout.bold()).monospacedDigit()
                } else {
                    Text(tr("暂无数据", "Unavailable")).font(.callout).foregroundStyle(.secondary)
                }
            }
            if value != nil && !info.isEmpty {
                Text(info.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
            }
        }.accessibilityElement(children: .combine)
    }

    private static func marketTime(_ raw: String) -> String {
        let iso = ISO8601DateFormatter()
        iso.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let fractional = iso.date(from: raw)
        iso.formatOptions = [.withInternetDateTime]
        guard let date = fractional ?? iso.date(from: raw) else { return raw }
        let format = DateFormatter()
        format.locale = Locale(identifier: "en_US_POSIX")
        format.timeZone = TimeZone(identifier: "America/New_York")
        format.dateFormat = "yyyy-MM-dd HH:mm z"
        return format.string(from: date)
    }

    private func dimension(_ title: String, _ d: SentinelReport.Dimension) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(d.score.map { title + "  " + String(format: "%.1f", $0) } ?? title).font(.headline)
            Text(d.summary)
        }
    }

    @ViewBuilder private func section(_ title: String, _ entries: [String]) -> some View {
        if !entries.isEmpty {
            DisclosureGroup(title) {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(entries.indices, id: \.self) { i in Text("• " + entries[i]) }
                }.frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
}

private struct SentinelHeadlineRow: View {
    let headline: SentinelReport.Headline
    let timestamp: String
    @ViewState private var hover = false

    var body: some View {
        Group {
            if let link = headline.link {
                Link(destination: link) { content(clickable: true) }
                    .buttonStyle(.plain)
                    .help(headline.url ?? headline.title)
            } else {
                content(clickable: false)
            }
        }
        .onHover { hover = $0 }
    }

    private func content(clickable: Bool) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .firstTextBaseline, spacing: 4) {
                Text(headline.title)
                    .foregroundStyle(clickable && hover ? Color.accentColor : Color.primary)
                if clickable {
                    Image(systemName: "arrow.up.right")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
            }
            Text(headline.source + " · " + timestamp).font(.caption).foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, 4)
        .padding(.horizontal, 6)
        .background(clickable && hover ? Color.accentColor.opacity(0.12) : Color.clear,
                    in: RoundedRectangle(cornerRadius: 6))
        .contentShape(Rectangle())
    }
}
