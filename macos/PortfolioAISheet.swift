import AppKit
import Foundation
import SwiftUI

struct PortfolioAIResult: Decodable {
    struct PortfolioDiagnosis: Decodable {
        let allocationSummary: String
        let pnlAndCostAnalysis: String
        let concentrationAndRisks: [String]
    }
    struct MacroEnvironment: Decodable {
        let marketTrendSummary: String
        let fearAndSentimentSummary: String
        let ratesInflationSummary: String
        let macroCatalysts: [String]
    }
    struct HoldingAnalysis: Decodable, Identifiable {
        let name: String
        let symbolOrTrack: String
        let weightPct: Double
        let riskLevel: String
        let marketAndTrend: String
        let fundamentalsAndNews: String
        let keyRisks: [String]
        let outlookAndAction: String

        var id: String { "\(name)-\(symbolOrTrack)" }
    }
    struct FutureOutlook: Decodable {
        let shortTerm: String
        let mediumTerm: String
        let actionPlan: [String]
    }
    struct MacroBar: Decodable {
        let vixLevel: Double?
        let vixVix3MRatio: Double?
        let cnnFearScore: Double?
        let cnnFearRatingZh: String?
        let dffPct: Double?
        let dgs10Pct: Double?
        let tips10YPct: Double?
        let breakeven10YPct: Double?
        let cpiYoyPct: Double?
        let cpiDate: String?
        let hyOasPct: Double?
        let spxDist50MaPct: Double?
        let ndxDist50MaPct: Double?
        let sseClose: Double?
        let sseDist50MaPct: Double?
    }
    struct HoldingMetricItem: Decodable {
        let symbol: String
        let trailingPe: Double?
        let forwardPe: Double?
        let eps: Double?
        let earningsDate: String?
        let earningsStatus: String?
        let yearLow: Double?
        let yearHigh: Double?
        let posIn52WPct: Double?
        let return20DPct: Double?
        let dist50MaPct: Double?
    }
    struct VerifiedNewsItem: Decodable, Identifiable {
        let topic: String
        let category: String?
        let title: String
        let source: String
        let publishedAt: String
        let url: String

        var id: String { url }
        var safeURL: URL? {
            guard let target = URL(string: url),
                  target.scheme?.lowercased() == "https",
                  let host = target.host, !host.isEmpty,
                  target.user == nil, target.password == nil else { return nil }
            return target
        }
    }

    let asOf: String
    let overallHealthRating: String
    let confidence: String
    let executiveSummary: String
    let portfolioDiagnosis: PortfolioDiagnosis
    let macroEnvironment: MacroEnvironment
    let holdingAnalyses: [HoldingAnalysis]
    let futureOutlook: FutureOutlook
    let missingDataWarnings: [String]
    let analysisMode: String
    let modelLabel: String?
    let generatedAt: String
    let macroBar: MacroBar
    let holdingMetrics: [HoldingMetricItem]?
    let verifiedNews: [VerifiedNewsItem]?

    var usedAI: Bool { analysisMode == "llm" }

    static func decode(_ data: Data) throws -> Self {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(Self.self, from: data)
    }

    func toMarkdownText() -> String {
        var lines: [String] = []
        lines.append("# Samuel AI 持仓总结报告 (\(asOf))")
        lines.append("综合评级：\(overallHealthRating) · 置信度：\(confidence)" + (modelLabel.map { " · 模型：\($0)" } ?? ""))
        lines.append("")
        lines.append("## 核心结论")
        lines.append(executiveSummary)
        lines.append("")
        lines.append("## 一、持仓结构与盈亏诊断")
        lines.append("- **配置与现金**：\(portfolioDiagnosis.allocationSummary)")
        lines.append("- **盈亏与成本**：\(portfolioDiagnosis.pnlAndCostAnalysis)")
        for risk in portfolioDiagnosis.concentrationAndRisks {
            lines.append("- ⚠️ \(risk)")
        }
        lines.append("")
        lines.append("## 二、市场趋势、情绪与利率通胀环境")
        lines.append("- **市场趋势**：\(macroEnvironment.marketTrendSummary)")
        lines.append("- **恐惧与贪婪情绪**：\(macroEnvironment.fearAndSentimentSummary)")
        lines.append("- **利率、通胀与信用流动性**：\(macroEnvironment.ratesInflationSummary)")
        for cat in macroEnvironment.macroCatalysts {
            lines.append("- 事件/催化：\(cat)")
        }
        lines.append("")
        lines.append("## 三、逐个标的解析与风险")
        for h in holdingAnalyses {
            lines.append("### \(h.name)（\(h.symbolOrTrack) · 占比 \(String(format: "%.2f%%", h.weightPct)) · 风险 \(h.riskLevel)）")
            lines.append("- **市场与趋势**：\(h.marketAndTrend)")
            lines.append("- **基本面/年报与新闻**：\(h.fundamentalsAndNews)")
            for r in h.keyRisks {
                lines.append("- 风险：\(r)")
            }
            lines.append("- **展望与建议**：\(h.outlookAndAction)")
            lines.append("")
        }
        lines.append("## 四、未来展望与行动建议")
        lines.append("- **短期 (1-4 周)**：\(futureOutlook.shortTerm)")
        lines.append("- **中期 (1-6 月)**：\(futureOutlook.mediumTerm)")
        for step in futureOutlook.actionPlan {
            lines.append("- [ ] \(step)")
        }
        return lines.joined(separator: "\n")
    }
}

@MainActor
final class PortfolioAIStore: ObservableObject {
    enum Failure { case modelNotConfigured, terminalUnavailable, helper(String) }

    @Published var forceRefresh = false
    @Published private(set) var busy = false
    @Published private(set) var cancelling = false
    @Published private(set) var result: PortfolioAIResult?
    @Published private(set) var failure: Failure?
    @Published private(set) var activeModel: String?
    @Published private(set) var cliTrace: SentinelCLITrace?

    private var loadedOnce = false
    private var runningTask: Task<Void, Never>?
    private var runningProcess: Process?

    func loadLatestIfNeeded() {
        guard !loadedOnce, !busy else { return }
        loadedOnce = true
        Task {
            guard let data = try? await SentinelHelper.output(["portfolio-ai", "latest"]) else { return }
            let trimmed = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty, let decoded = try? PortfolioAIResult.decode(data) else { return }
            if !busy {
                result = decoded
                failure = nil
            }
        }
    }

    func startAnalysis() {
        guard !busy else { return }
        cliTrace?.discard()
        cliTrace = nil
        busy = true
        failure = nil
        activeModel = nil

        var args = ["portfolio-ai", "run"]
        if forceRefresh { args.append("--force-refresh") }

        runningTask = Task { [weak self] in
            guard let self else { return }
            var traceEnd: String?
            defer {
                if Task.isCancelled {
                    traceEnd = "AI 持仓总结已取消 / Portfolio AI canceled"
                }
                self.cliTrace?.finish(traceEnd)
                self.runningTask = nil
                self.busy = false
                self.cancelling = false
            }
            do {
                let settingsData = try await self.runHelper(["settings", "get"])
                let prefs = try JSONDecoder().decode(SentinelSettingsView.Values.self, from: settingsData)
                guard let label = prefs.modelLabel else {
                    self.failure = .modelNotConfigured
                    return
                }
                self.activeModel = label
                if prefs.backend != "api", let trace = try? SentinelCLITrace(label: label) {
                    self.cliTrace = trace
                    args.append(contentsOf: ["--progress-file", trace.output.path])
                }
                let data = try await self.runHelper(args)
                self.result = try PortfolioAIResult.decode(data)
            } catch {
                if !Task.isCancelled {
                    traceEnd = "分析未完成 / Analysis failed"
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
        workspace.open([command], withApplicationAt: terminal, configuration: .init()) { [weak self] _, err in
            guard err != nil else { return }
            Task { @MainActor [weak self] in
                if self?.cliTrace?.command == command {
                    self?.failure = .terminalUnavailable
                }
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
struct PortfolioAISheet: View {
    @ObservedObject var store: PortfolioAIStore
    let english: Bool
    let upIsRed: Bool
    let onClose: () -> Void

    @ViewState private var showingSettings = false
    @ViewState private var copiedFeedback = false

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        Group {
            if showingSettings {
                SentinelSettingsView(
                    english: english,
                    back: { showingSettings = false },
                    saved: { showingSettings = false }
                )
            } else {
                mainBody
            }
        }
        .frame(width: 820, height: 640)
        .onAppear { store.loadLatestIfNeeded() }
    }

    private var mainBody: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                Image(systemName: "sparkles").foregroundStyle(.tint).font(.title3)
                VStack(alignment: .leading, spacing: 2) {
                    Text(tr("AI 持仓与市场深度总结", "AI Portfolio & Macro Analysis")).font(.headline)
                    if let res = store.result {
                        HStack(spacing: 6) {
                            Text(res.usedAI ? tr("AI 深度研判", "AI Report") : tr("量化数据回退", "Quant Fallback"))
                                .foregroundStyle(res.usedAI ? .green : .orange)
                            if let model = res.modelLabel, !model.isEmpty {
                                Text("· \(model)")
                            }
                            Text("· \(res.generatedAt)")
                        }
                        .font(.caption2).foregroundStyle(.secondary)
                    } else {
                        Text(tr("结合持仓盈亏、市场趋势、VIX/CNN 恐慌指数、利率通胀、财报年报与公司新闻生成深度总结",
                                "Synthesizes portfolio P&L, market trend, fear gauge, rates/inflation, earnings & news."))
                            .font(.caption2).foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if let res = store.result {
                    Button {
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(res.toMarkdownText(), forType: .string)
                        copiedFeedback = true
                        Task {
                            try? await Task.sleep(nanoseconds: 2_000_000_000)
                            copiedFeedback = false
                        }
                    } label: {
                        Label(copiedFeedback ? tr("已复制", "Copied") : tr("复制报告", "Copy"), systemImage: "doc.on.doc")
                    }
                    .controlSize(.small)
                }
                Button {
                    showingSettings = true
                } label: {
                    Image(systemName: "gearshape")
                }
                .help(tr("数据与模型设置", "Data and model settings"))
                .disabled(store.busy)

                Button(tr("关闭", "Close"), action: onClose)
            }

            HStack(spacing: 10) {
                Button {
                    store.startAnalysis()
                } label: {
                    Label(store.result == nil ? tr("开始 AI 分析", "Generate AI Summary") : tr("重新分析", "Re-analyze"),
                          systemImage: "sparkles")
                }
                .buttonStyle(.borderedProminent)
                .disabled(store.busy)

                Toggle(tr("强制刷新行情/宏观数据", "Force refresh macro & news"), isOn: $store.forceRefresh)
                    .toggleStyle(.checkbox)
                    .font(.caption)
                    .disabled(store.busy)

                Spacer()
                if store.cliTrace != nil {
                    Button(tr("打开 CLI", "Open CLI"), action: store.openCLI)
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                }
                if store.busy {
                    Button(tr("取消", "Cancel"), action: store.stop)
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .disabled(store.cancelling)
                }
            }

            if store.busy {
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text(store.cancelling
                         ? tr("正在取消分析…", "Canceling…")
                         : tr("正在抓取持仓基本面/年报新闻、宏观利率通胀并调用 \(store.activeModel ?? "AI 模型")（可能需要 20–90 秒）…",
                              "Collecting fundamentals/macro/news and calling \(store.activeModel ?? "AI")…"))
                        .font(.callout).foregroundStyle(.secondary)
                }
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.accentColor.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
            }

            if let failure = store.failure {
                failureBanner(failure)
            }

            Divider()

            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if let res = store.result {
                        if store.busy {
                            Text(tr("下方展示的是上一次生成的报告，新报告完成后将自动更新。",
                                    "Showing previous report while new analysis runs."))
                                .font(.caption).foregroundStyle(.secondary)
                        }
                        reportContent(res)
                    } else if !store.busy && store.failure == nil {
                        emptyPromptCard
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .textSelection(.enabled)
            }
        }
        .padding(16)
    }

    @ViewBuilder
    private func failureBanner(_ failure: PortfolioAIStore.Failure) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.orange)
            switch failure {
            case .modelNotConfigured:
                Text(tr("尚未配置 AI 模型。请点击配置 Antigravity / OpenCode / Codex / Claude CLI 或 OpenAI API。",
                        "No AI model configured. Open settings to configure CLI or API."))
                    .font(.callout)
                Spacer()
                Button(tr("打开设置", "Settings")) { showingSettings = true }
            case .terminalUnavailable:
                Text(tr("无法打开「终端」查看 CLI 实时日志。", "Could not launch Terminal for CLI log."))
                    .font(.callout)
            case .helper(let msg):
                Text(msg).font(.callout).foregroundStyle(.red)
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
    }

    private var emptyPromptCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(tr("一键分析内容包含：", "What this analysis covers:")).font(.callout.bold())
            Text(tr("1. **持仓全景诊断**：核对总投入、当前总资产、现金缓冲、清仓亏损与浮盈亏结构、账户/币种分散度及数据缺失提示。",
                    "1. Portfolio diagnosis: net invested vs total assets, cash buffer, realized vs unrealized P&L, diversification."))
            Text(tr("2. **市场趋势与恐慌程度**：美股 SPX / NDX 及 A 股上证 / 创业板均线位置、RSI、RSP/SPY 广度、VIX 期限结构与 CNN 恐惧贪婪指数。",
                    "2. Market trend & fear: SPX/NDX/CN indices moving averages, VIX term structure, CNN Fear & Greed."))
            Text(tr("3. **利率、通胀与流动性**：美联储政策利率 DFF、2Y/10Y 美债、10Y 实际利率、盈亏平衡通胀预期、最新 CPI 同比、HY OAS 信用利差及净流动性。",
                    "3. Rates & inflation: Fed funds, 2Y/10Y yields, 10Y TIPS, breakeven inflation, CPI YoY, HY OAS, net liquidity."))
            Text(tr("4. **逐个标的拆解与新闻年报**：结合 PE/EPS、财报年报日期、52周区间及近期公司/市场新闻解析风险与展望。",
                    "4. Per-holding deep dive: valuation, earnings/annual report dates, 52W range, company & market news, risks and outlook."))
        }
        .font(.callout)
        .foregroundStyle(.secondary)
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.secondary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10))
    }

    @ViewBuilder
    private func reportContent(_ r: PortfolioAIResult) -> some View {
        macroMetricsStrip(r.macroBar)

        // 1. Executive Summary
        sectionCard(title: tr("核心总结", "Executive Summary"),
                    badge: r.overallHealthRating,
                    badgeColor: healthColor(r.overallHealthRating)) {
            Text(r.executiveSummary).font(.callout).fixedSize(horizontal: false, vertical: true)
            Text(tr("分析置信度: ", "Confidence: ") + confidenceLabel(r.confidence))
                .font(.caption).foregroundStyle(.secondary)
        }

        // 2. Portfolio Diagnosis
        sectionCard(title: tr("一、持仓与盈亏诊断", "1. Portfolio & P&L Diagnosis")) {
            labeledBlock(tr("资产配置与现金", "Allocation & Cash"), r.portfolioDiagnosis.allocationSummary)
            labeledBlock(tr("盈亏与成本拆解", "P&L & Cost Structure"), r.portfolioDiagnosis.pnlAndCostAnalysis)
            if !r.portfolioDiagnosis.concentrationAndRisks.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text(tr("关键组合风险点", "Key Portfolio Risks")).font(.caption.bold()).foregroundStyle(.orange)
                    ForEach(r.portfolioDiagnosis.concentrationAndRisks, id: \.self) { item in
                        Text("• \(item)").font(.callout)
                    }
                }
            }
        }

        // 3. Macro, Fear, Rates & Inflation
        sectionCard(title: tr("二、市场趋势、恐惧程度与利率通胀环境", "2. Market Trend, Sentiment, Rates & Inflation")) {
            labeledBlock(tr("大盘趋势与广度", "Market Trend & Breadth"), r.macroEnvironment.marketTrendSummary)
            labeledBlock(tr("恐惧与市场情绪", "Fear & Sentiment"), r.macroEnvironment.fearAndSentimentSummary)
            labeledBlock(tr("利率、通胀与流动性信用", "Rates, Inflation & Credit"), r.macroEnvironment.ratesInflationSummary)
            if !r.macroEnvironment.macroCatalysts.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text(tr("近期宏观催化与要闻", "Macro Catalysts & Headlines")).font(.caption.bold()).foregroundStyle(.secondary)
                    ForEach(r.macroEnvironment.macroCatalysts, id: \.self) { item in
                        Text("• \(item)").font(.callout)
                    }
                }
            }
        }

        // 4. Per-Holding Market, Fundamentals/Annual Report/News & Risk Analysis
        if !r.holdingAnalyses.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                Text(tr("三、投入标的深度解析（市场、财报/新闻、风险与建议）", "3. Holding-by-Holding Analysis"))
                    .font(.subheadline.bold())
                let metricBySym = Dictionary(uniqueKeysWithValues: (r.holdingMetrics ?? []).map { ($0.symbol, $0) })
                ForEach(r.holdingAnalyses) { h in
                    holdingCard(h, metric: findMetric(for: h.symbolOrTrack, in: metricBySym))
                }
            }
        }

        // 5. Future Outlook & Action Plan
        sectionCard(title: tr("四、未来展望与可执行行动清单", "4. Future Outlook & Action Plan")) {
            labeledBlock(tr("短期展望 (1–4 周)", "Short-Term Outlook (1–4W)"), r.futureOutlook.shortTerm)
            labeledBlock(tr("中期展望 (1–6 个月)", "Medium-Term Outlook (1–6M)"), r.futureOutlook.mediumTerm)
            VStack(alignment: .leading, spacing: 4) {
                Text(tr("建议行动清单", "Action Plan")).font(.caption.bold()).foregroundStyle(.tint)
                ForEach(Array(r.futureOutlook.actionPlan.enumerated()), id: \.offset) { idx, item in
                    Text("\(idx + 1). \(item)").font(.callout)
                }
            }
        }

        // 6. Verified News Links (Company, Earnings/Annual Report & Macro)
        if let news = r.verifiedNews, !news.isEmpty {
            sectionCard(title: tr("核实参考新闻与财报/宏观动态", "Verified Reference News")) {
                ForEach(news) { item in
                    HStack(alignment: .top, spacing: 8) {
                        Text("[\(item.topic)" + (item.category.map { "·\($0)" } ?? "") + "]")
                            .font(.caption.bold())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                        if let url = item.safeURL {
                            Link(item.title, destination: url)
                                .font(.callout)
                                .lineLimit(2)
                        } else {
                            Text(item.title).font(.callout).lineLimit(2)
                        }
                        Spacer(minLength: 4)
                        Text("\(item.source) · \(item.publishedAt)")
                            .font(.caption2).foregroundStyle(.secondary).monospacedDigit()
                            .fixedSize()
                    }
                }
            }
        }

        // 7. Data Limitations / Missing Warnings
        if !r.missingDataWarnings.isEmpty {
            VStack(alignment: .leading, spacing: 4) {
                Text(tr("数据覆盖与局限提示", "Data Coverage Notes")).font(.caption.bold()).foregroundStyle(.orange)
                ForEach(r.missingDataWarnings, id: \.self) { w in
                    Text("• \(w)").font(.caption).foregroundStyle(.secondary)
                }
            }
            .padding(10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.orange.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        }
    }

    private func macroMetricsStrip(_ m: PortfolioAIResult.MacroBar) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                if let vix = m.vixLevel {
                    macroChip(title: "VIX 恐慌", val: String(format: "%.2f", vix),
                              sub: m.vixVix3MRatio.map { String(format: "VIX/3M %.2f", $0) })
                }
                if let cnn = m.cnnFearScore {
                    macroChip(title: "CNN 情绪", val: String(format: "%.0f/100", cnn), sub: m.cnnFearRatingZh)
                }
                if let dff = m.dffPct {
                    macroChip(title: "Fed 利率", val: String(format: "%.2f%%", dff),
                              sub: m.dgs10Pct.map { String(format: "10Y美债 %.2f%%", $0) })
                }
                if let cpi = m.cpiYoyPct {
                    macroChip(title: "美国 CPI", val: String(format: "%.2f%%", cpi),
                              sub: m.breakeven10YPct.map { String(format: "通胀预期 %.2f%%", $0) })
                } else if let be = m.breakeven10YPct {
                    macroChip(title: "10Y 通胀预期", val: String(format: "%.2f%%", be),
                              sub: m.tips10YPct.map { String(format: "实际利率 %.2f%%", $0) })
                }
                if let hy = m.hyOasPct {
                    macroChip(title: "信用利差 HY", val: String(format: "%.2f%%", hy), sub: "高收益债 OAS")
                }
                if let ndx = m.ndxDist50MaPct {
                    macroChip(title: "NDX 50日线", val: String(format: "%+.2f%%", ndx),
                              sub: m.spxDist50MaPct.map { String(format: "SPX %+.2f%%", $0) })
                }
                if let sse = m.sseClose {
                    macroChip(title: "上证指数", val: String(format: "%.2f", sse),
                              sub: m.sseDist50MaPct.map { String(format: "50日线 %+.2f%%", $0) })
                }
            }
        }
    }

    private func macroChip(title: String, val: String, sub: String?) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).font(.caption2).foregroundStyle(.secondary)
            Text(val).font(.callout.bold().monospacedDigit())
            if let sub, !sub.isEmpty {
                Text(sub).font(.caption2.monospacedDigit()).foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 6)
        .background(Color.secondary.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
    }

    private func holdingCard(_ h: PortfolioAIResult.HoldingAnalysis, metric: PortfolioAIResult.HoldingMetricItem?) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(h.name).font(.callout.bold())
                Text(h.symbolOrTrack)
                    .font(.caption.monospacedDigit())
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .background(Color.secondary.opacity(0.14), in: Capsule())
                Text(String(format: tr("占比 %.2f%%", "Weight %.2f%%"), h.weightPct))
                    .font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                Spacer()
                Text(riskLabel(h.riskLevel))
                    .font(.caption2.weight(.semibold))
                    .padding(.horizontal, 7).padding(.vertical, 2)
                    .background(riskColor(h.riskLevel).opacity(0.15), in: Capsule())
                    .foregroundStyle(riskColor(h.riskLevel))
            }
            if let m = metric {
                HStack(spacing: 12) {
                    if let r20 = m.return20DPct { Text(String(format: "20日 %+.2f%%", r20)) }
                    if let ma50 = m.dist50MaPct { Text(String(format: "50日线 %+.2f%%", ma50)) }
                    if let pos52 = m.posIn52WPct { Text(String(format: "52周分位 %.0f%%", pos52)) }
                    if let pe = m.trailingPe { Text(String(format: "PE(TTM) %.2f", pe)) }
                    if let fpe = m.forwardPe { Text(String(format: "远期PE %.2f", fpe)) }
                    if let eps = m.eps { Text(String(format: "EPS %.2f", eps)) }
                    if let ed = m.earningsDate, !ed.isEmpty {
                        Text(tr("财报/年报 ", "Earnings ") + ed + (m.earningsStatus.map { " (\($0))" } ?? ""))
                    }
                }
                .font(.caption2.monospacedDigit()).foregroundStyle(.secondary)
            }
            labeledBlock(tr("市场与趋势", "Market & Trend"), h.marketAndTrend)
            labeledBlock(tr("基本面、财报年报与新闻", "Fundamentals & News"), h.fundamentalsAndNews)
            if !h.keyRisks.isEmpty {
                VStack(alignment: .leading, spacing: 2) {
                    Text(tr("核心风险", "Key Risks")).font(.caption.bold()).foregroundStyle(.orange)
                    ForEach(h.keyRisks, id: \.self) { r in
                        Text("• \(r)").font(.callout)
                    }
                }
            }
            labeledBlock(tr("展望与操作建议", "Outlook & Action"), h.outlookAndAction)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.secondary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10))
    }

    private func findMetric(for label: String, in map: [String: PortfolioAIResult.HoldingMetricItem]) -> PortfolioAIResult.HoldingMetricItem? {
        if let exact = map[label] { return exact }
        return map.values.first { label.contains($0.symbol) }
    }

    private func sectionCard<Content: View>(title: String, badge: String? = nil, badgeColor: Color = .accentColor, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(title).font(.subheadline.bold())
                Spacer()
                if let badge, !badge.isEmpty {
                    Text(badge)
                        .font(.caption.weight(.semibold))
                        .padding(.horizontal, 8).padding(.vertical, 3)
                        .background(badgeColor.opacity(0.15), in: Capsule())
                        .foregroundStyle(badgeColor)
                }
            }
            content()
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.secondary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10))
    }

    private func labeledBlock(_ label: String, _ text: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.caption.bold()).foregroundStyle(.secondary)
            Text(text).font(.callout).fixedSize(horizontal: false, vertical: true)
        }
    }

    private func riskColor(_ raw: String) -> Color {
        switch raw {
        case "high": return .red
        case "low": return .green
        default: return .orange
        }
    }

    private func riskLabel(_ raw: String) -> String {
        switch raw {
        case "high": return tr("高风险", "High Risk")
        case "low": return tr("低风险", "Low Risk")
        default: return tr("中风险", "Medium Risk")
        }
    }

    private func healthColor(_ rating: String) -> Color {
        if rating.contains("稳健") || rating.contains("攻") { return .green }
        if rating.contains("承压") || rating.contains("偏高") { return .red }
        return .orange
    }

    private func confidenceLabel(_ c: String) -> String {
        switch c {
        case "high": return tr("高 (High)", "High")
        case "low": return tr("低 (Low)", "Low")
        default: return tr("中 (Medium)", "Medium")
        }
    }
}
