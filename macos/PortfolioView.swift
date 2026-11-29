import AppKit
import SwiftUI
import UniformTypeIdentifiers

// MARK: - Formatting Helpers

enum PortfolioFormat {
    private static func makeFormatter(decimals: Int, signed: Bool = false) -> NumberFormatter {
        let nf = NumberFormatter()
        nf.numberStyle = .decimal
        nf.locale = Locale(identifier: "en_US_POSIX")
        nf.minimumFractionDigits = decimals
        nf.maximumFractionDigits = decimals
        nf.usesGroupingSeparator = true
        if signed {
            nf.positivePrefix = "+"
            nf.negativePrefix = "−"
        } else {
            nf.negativePrefix = "−"
        }
        return nf
    }

    private static let amount2 = makeFormatter(decimals: 2, signed: false)
    private static let signedAmount2 = makeFormatter(decimals: 2, signed: true)
    private static let price2 = makeFormatter(decimals: 2, signed: false)
    private static let price3 = makeFormatter(decimals: 3, signed: false)

    static func amount(_ value: Double?, signed: Bool = false) -> String {
        guard let value, value.isFinite else { return "—" }
        let normalized = abs(value) < 0.0005 ? 0.0 : value
        if signed {
            return signedAmount2.string(from: NSNumber(value: normalized)) ?? String(format: "%+.2f", normalized)
        }
        return amount2.string(from: NSNumber(value: normalized)) ?? String(format: "%.2f", normalized)
    }

    static func price(_ value: Double?, decimals: Int) -> String {
        guard let value, value.isFinite else { return "—" }
        let fmt = decimals == 3 ? price3 : price2
        return fmt.string(from: NSNumber(value: value)) ?? String(format: "%.*f", decimals, value)
    }

    static func shares(_ value: Double?) -> String {
        guard let value, value.isFinite else { return "—" }
        let nf = NumberFormatter()
        nf.numberStyle = .decimal
        nf.locale = Locale(identifier: "en_US_POSIX")
        nf.minimumFractionDigits = 0
        nf.maximumFractionDigits = 4
        nf.usesGroupingSeparator = true
        return nf.string(from: NSNumber(value: value)) ?? String(format: "%.4g", value)
    }

    static func percent(_ value: Double?, signed: Bool = false) -> String {
        guard let value, value.isFinite else { return "—" }
        let norm = abs(value) < 0.005 ? 0.0 : value
        if signed {
            if norm < 0 {
                return String(format: "−%.2f%%", abs(norm))
            }
            return String(format: "+%.2f%%", norm)
        }
        return String(format: "%.2f%%", norm)
    }

    static func suggestedExportFilename(valuedAt: String) -> String {
        let digits = valuedAt.prefix(19).filter { $0.isNumber }
        if digits.count >= 14 {
            let datePart = String(digits.prefix(8))
            let timePart = String(digits.dropFirst(8).prefix(6))
            return "Samuel_持仓_\(datePart)_\(timePart).xlsx"
        }
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyyMMdd_HHmmss"
        return "Samuel_持仓_\(df.string(from: Date())).xlsx"
    }
}

enum PortfolioSheet: Identifiable {
    case addOrTrade(mode: String, txType: String, account: String, market: String, code: String, name: String)
    case importPreview(path: String, preview: ImportPreview)
    case supplement(position: PositionSnapshot, initialTab: String)
    case split(position: PositionSnapshot)
    case netInvested(known: Bool, amount: String)
    case ledger
    case editTx(tx: TransactionView)
    case aiSummary

    var id: String {
        switch self {
        case .addOrTrade(let m, let t, let a, let mk, let c, _):
            return "add-\(m)-\(t)-\(a)-\(mk)-\(c)"
        case .importPreview(let p, _):
            return "import-\(p)"
        case .supplement(let pos, let tab):
            return "supp-\(pos.id)-\(tab)"
        case .split(let pos):
            return "split-\(pos.id)"
        case .netInvested:
            return "net"
        case .ledger:
            return "ledger"
        case .editTx(let tx):
            return "edit-\(tx.id)"
        case .aiSummary:
            return "ai-summary"
        }
    }
}

@MainActor
struct PortfolioView: View {
    @ObservedObject var feed: Feed
    @ObservedObject var aiStore: PortfolioAIStore
    let hostWindow: () -> NSWindow?

    @ViewState private var activeSheet: PortfolioSheet?
    @ViewState private var selectedRowID: String?
    @ViewState private var bannerMessage: String?
    @ViewState private var bannerError: String?
    @ViewState private var exportedFileURL: URL?
    @ViewState private var exporting = false
    @ViewState private var refreshing = false
    @ViewState private var pendingDeletePosition: PositionSnapshot?
    @ViewState private var pendingDeleteHasTrades = false

    private var english: Bool { feed.frame?.language == "en" }
    private var upIsRed: Bool { feed.frame?.upIsRed ?? false }
    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        let snap = feed.portfolio
        VStack(alignment: .leading, spacing: 12) {
            header(snap)
            banners(snap)
            if let snap {
                summaryCards(snap)
                if snap.isEmpty {
                    emptyOnboarding
                } else {
                    if snap.accounts.count >= 2 {
                        accountBar(snap)
                    }
                    holdingsTable(snap)
                    inspectorBar(snap)
                }
            } else {
                VStack(spacing: 10) {
                    ProgressView()
                    Text(tr("正在读取持仓账本…", "Loading portfolio ledger…"))
                        .foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .sheet(item: $activeSheet) { sheet in
            sheetContent(sheet)
        }
        .alert(
            pendingDeleteHasTrades
                ? tr("确认删除标的及其买卖记录？", "Delete Holding and Its Trades?")
                : tr("确认删除该标的？", "Delete Holding?"),
            isPresented: Binding(
                get: { pendingDeletePosition != nil },
                set: { if !$0 { pendingDeletePosition = nil; pendingDeleteHasTrades = false } }
            ),
            presenting: pendingDeletePosition
        ) { pos in
            Button(tr("取消", "Cancel"), role: .cancel) {
                pendingDeletePosition = nil
                pendingDeleteHasTrades = false
            }
            Button(
                pendingDeleteHasTrades ? tr("连同买卖记录一并删除", "Delete Holding & Trades") : tr("确认删除", "Delete"),
                role: .destructive
            ) {
                let withTrades = pendingDeleteHasTrades
                pendingDeletePosition = nil
                pendingDeleteHasTrades = false
                Task { await executeDeletePosition(pos, deleteTrades: withTrades) }
            }
        } message: { pos in
            if pendingDeleteHasTrades {
                Text(tr("「\(pos.name)」包含建账后的买入/卖出记录。若实际已卖出清仓，请取消后使用「卖出」；确认删除将一并撤销其买卖记录并重算账户现金。",
                        "\"\(pos.name)\" has recorded buy/sell trades. Use Sell for real exits; deleting will reverse those trades and recalculate cash."))
            } else {
                Text(tr("将从「\(pos.account)」移除期初标的「\(pos.name)」，现金余额与累计净投入保持不变。",
                        "Removes opening holding \"\(pos.name)\" from \"\(pos.account)\". Cash and net invested stay unchanged."))
            }
        }
        .onAppear {
            if feed.portfolio == nil {
                Task { _ = try? await feed.portfolioCall("portfolio_snapshot") }
            }
        }
    }

    // MARK: - Header

    private func header(_ snap: PortfolioSnapshot?) -> some View {
        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    Text(tr("我的持仓", "My Portfolio"))
                        .font(.title2.bold())
                    if let snap {
                        Text("#\(snap.revision)")
                            .font(.caption.monospacedDigit())
                            .padding(.horizontal, 6).padding(.vertical, 2)
                            .background(Color.secondary.opacity(0.14), in: Capsule())
                            .foregroundStyle(.secondary)
                    }
                }
                HStack(spacing: 8) {
                    Text(tr("人民币 CNY", "Base CNY"))
                    if let snap {
                        Text("·")
                        Text(tr("估值时点 ", "Valued ") + snap.valuedAt)
                            .monospacedDigit()
                        if let fx = snap.fx, let rate = fx.rate {
                            Text("·")
                            Text(String(format: "1 USD = %.4f CNY", rate) + (fx.cached == true ? tr(" (缓存)", " (cached)") : ""))
                                .monospacedDigit()
                                .help((fx.source) + (fx.at.map { " · \($0)" } ?? ""))
                        }
                    }
                }
                .font(.caption)
                .foregroundStyle(.secondary)
                if let tags = snap?.valuationTags, !tags.isEmpty {
                    HStack(spacing: 6) {
                        ForEach(tags, id: \.self) { tag in
                            Text(tag)
                                .font(.caption2.weight(.medium))
                                .padding(.horizontal, 7).padding(.vertical, 2)
                                .background(Color.orange.opacity(0.14), in: Capsule())
                                .foregroundStyle(.orange)
                        }
                    }
                }
            }
            Spacer(minLength: 8)
            HStack(spacing: 8) {
                Button {
                    activeSheet = .aiSummary
                } label: {
                    if aiStore.busy {
                        HStack(spacing: 5) {
                            ProgressView().controlSize(.mini)
                            Text(tr("AI 总结中", "AI…"))
                        }
                    } else {
                        Label(tr("AI 总结", "AI Summary"), systemImage: "sparkles")
                    }
                }
                .help(tr("结合宏观趋势、恐慌指数、利率通胀与公司财报新闻深度分析持仓",
                         "Analyze portfolio against macro trend, fear index, rates/inflation, earnings & news"))
                .disabled(snap == nil || snap?.isEmpty == true)

                Button {
                    activeSheet = .addOrTrade(mode: "tx", txType: "buy", account: snap?.accounts.first?.account ?? "券商", market: "", code: "", name: "")
                } label: {
                    Label(tr("添加持仓／记交易", "Add / Trade"), systemImage: "plus.circle")
                }

                Button {
                    activeSheet = .ledger
                } label: {
                    Label(tr("资金流水", "Ledger"), systemImage: "list.bullet.rectangle")
                }

                Menu {
                    Button(tr("导入期初快照文件…", "Import Opening Snapshot…")) {
                        openImportFilePanel()
                    }
                    Button(tr("录入期初持仓 / 余额…", "Add Opening Position / Balance…")) {
                        activeSheet = .addOrTrade(mode: "opening", txType: "buy", account: snap?.accounts.first?.account ?? "券商", market: "", code: "", name: "")
                    }
                    Button(tr("补录 / 修改期初净投入…", "Set Opening Net Invested…")) {
                        let known = snap?.summary.netInvestedKnown ?? false
                        let cur = snap?.summary.netInvestedCny.map { String(format: "%.2f", $0) } ?? ""
                        activeSheet = .netInvested(known: known, amount: cur)
                    }
                } label: {
                    Label(tr("期初/补录", "Opening"), systemImage: "tray.and.arrow.down")
                }

                Button {
                    refreshing = true
                    Task {
                        _ = try? await feed.portfolioCall("portfolio_refresh")
                        refreshing = false
                    }
                } label: {
                    if refreshing {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "arrow.clockwise")
                    }
                }
                .help(tr("刷新持仓行情与汇率", "Refresh portfolio quotes & FX"))

                Button {
                    if let snap { startExport(snap) }
                } label: {
                    Label(tr("导出 Excel", "Export Excel"), systemImage: "square.and.arrow.up")
                }
                .buttonStyle(.borderedProminent)
                .disabled(snap == nil || exporting)
            }
        }
    }

    // MARK: - Banners

    @ViewBuilder
    private func banners(_ snap: PortfolioSnapshot?) -> some View {
        if let err = snap?.loadError, !err.isEmpty {
            HStack(spacing: 10) {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.red)
                Text(err).font(.callout)
                Spacer()
                Button(tr("备份损坏文件并新建空账本", "Backup & Reset Ledger")) {
                    Task {
                        do {
                            let rep = try await feed.portfolioCall("portfolio_reset_corrupt")
                            if rep.ok {
                                bannerMessage = tr("已备份损坏文件至: ", "Backed up corrupt file to: ") + (rep.backupPath ?? "")
                                bannerError = nil
                            } else {
                                bannerError = rep.error
                            }
                        } catch {
                            bannerError = error.localizedDescription
                        }
                    }
                }
            }
            .padding(10)
            .background(Color.red.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
        }
        if let msg = bannerMessage {
            HStack(spacing: 8) {
                Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
                Text(msg).font(.callout)
                Spacer()
                if let url = exportedFileURL {
                    Button(tr("在访达中显示", "Reveal in Finder")) {
                        NSWorkspace.shared.activateFileViewerSelecting([url])
                    }
                }
                Button { bannerMessage = nil; exportedFileURL = nil } label: {
                    Image(systemName: "xmark")
                }.buttonStyle(.plain)
            }
            .padding(8)
            .background(Color.green.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
        }
        if let err = bannerError {
            HStack(spacing: 8) {
                Image(systemName: "xmark.octagon.fill").foregroundStyle(.red)
                Text(err).font(.callout)
                Spacer()
                Button { bannerError = nil } label: { Image(systemName: "xmark") }.buttonStyle(.plain)
            }
            .padding(8)
            .background(Color.red.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
        }
        if let snap, (snap.quoteError?.isEmpty == false || (snap.missingReasons?.isEmpty == false)) {
            let text = ([snap.quoteError].compactMap { $0 }.filter { !$0.isEmpty } + (snap.missingReasons ?? [])).joined(separator: "；")
            if !text.isEmpty {
                HStack(spacing: 8) {
                    Image(systemName: "info.circle").foregroundStyle(.orange)
                    Text(text).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                }
                .padding(.horizontal, 10).padding(.vertical, 6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.orange.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
            }
        }
    }

    // MARK: - Summary Cards

    private func summaryCards(_ snap: PortfolioSnapshot) -> some View {
        let sum = snap.summary
        return HStack(spacing: 8) {
            // Card 1: Total Net Invested
            summaryCard(
                title: tr("总投入资产（累计净投入）", "Total Invested (Net)"),
                value: sum.netInvestedKnown ? PortfolioFormat.amount(sum.netInvestedCny) : tr("待补录", "Pending"),
                valueColor: sum.netInvestedKnown ? .primary : .secondary,
                subtitle: sum.netInvestedKnown ? tr("期初净投入 + 外部出入金", "Opening + net external flows") : tr("点击补充期初累计净投入", "Click to enter opening net invested"),
                action: {
                    activeSheet = .netInvested(known: sum.netInvestedKnown, amount: sum.netInvestedCny.map { String(format: "%.2f", $0) } ?? "")
                }
            )

            // Card 2: Total Assets
            let totalSub: String = {
                if sum.totalAssetsPending {
                    return tr("已估值部分: ", "Valued portion: ") + PortfolioFormat.amount(sum.valuedTotalAssetsCny)
                }
                if !snap.accounts.isEmpty {
                    return snap.accounts.prefix(3).map {
                        "\($0.account) \(PortfolioFormat.amount($0.totalAssetsCny))"
                    }.joined(separator: " · ")
                }
                return tr("含全部账户持仓与现金", "All accounts holdings + cash")
            }()
            summaryCard(
                title: tr("当前总资产", "Total Assets"),
                value: sum.totalAssetsPending ? tr("待估值", "Pending") : PortfolioFormat.amount(sum.totalAssetsCny),
                valueColor: sum.totalAssetsPending ? .orange : .primary,
                subtitle: totalSub,
                highlighted: true
            )

            // Card 3: Cash
            let cashSub: String = {
                var parts: [String] = []
                let totalCNY = snap.accounts.reduce(0.0) { $0 + $1.cashCny }
                let totalUSD = snap.accounts.reduce(0.0) { $0 + $1.cashUsd }
                if abs(totalCNY) > 0.004 || abs(totalUSD) < 0.004 {
                    parts.append("CNY \(PortfolioFormat.amount(totalCNY))")
                }
                if abs(totalUSD) > 0.004 {
                    parts.append("USD \(PortfolioFormat.amount(totalUSD))")
                }
                return parts.joined(separator: " · ")
            }()
            summaryCard(
                title: tr("现金", "Cash"),
                value: sum.cashTotalCny == nil ? tr("待估值", "Pending") : PortfolioFormat.amount(sum.cashTotalCny),
                valueColor: sum.cashTotalCny == nil ? .orange : .primary,
                subtitle: cashSub.isEmpty ? tr("可用资金余额", "Available cash") : cashSub
            )

            // Card 4: Unrealized PnL
            let pnlValue: String = {
                if sum.unrealizedPending {
                    return sum.hasMissingHistoricalFx ? tr("待补录", "Pending FX") : tr("待估值", "Pending")
                }
                return PortfolioFormat.amount(sum.unrealizedPnlCny, signed: true)
            }()
            let pnlColor: Color = sum.unrealizedPending ? .orange : changeTint(sum.unrealizedPnlCny, upIsRed)
            let pnlSub: String = {
                var items: [String] = []
                if let ret = sum.unrealizedReturnPct {
                    items.append(tr("收益率 ", "Return ") + PortfolioFormat.percent(ret, signed: true))
                }
                if let cost = sum.positionsCostCny {
                    items.append((sum.hasInferredSnapshotCost ? tr("推算成本 ", "Inferred ") : tr("成本 ", "Cost ")) + PortfolioFormat.amount(cost))
                }
                if items.isEmpty && sum.unrealizedPending {
                    return tr("已估值部分盈亏: ", "Valued P&L: ") + PortfolioFormat.amount(sum.valuedUnrealizedPnlCny, signed: true)
                }
                return items.joined(separator: " · ")
            }()
            summaryCard(
                title: tr("当前持仓浮盈亏", "Unrealized P&L"),
                value: pnlValue,
                valueColor: pnlColor,
                subtitle: pnlSub
            )

            // Card 5: Closed Loss = Total Invested - Total Assets - Current Holding Loss
            let closedPending = !sum.netInvestedKnown || (sum.closedLossPending ?? false)
            let closedValue: String = {
                if !sum.netInvestedKnown { return tr("待补录", "Pending") }
                if sum.closedLossPending == true {
                    return sum.hasMissingHistoricalFx ? tr("待补录", "Pending FX") : tr("待估值", "Pending")
                }
                return PortfolioFormat.amount(sum.closedLossCny)
            }()
            let closedColor: Color = {
                if !sum.netInvestedKnown { return .secondary }
                if closedPending { return .orange }
                return changeTint(sum.closedLossCny.map { -$0 }, upIsRed)
            }()
            summaryCard(
                title: tr("清仓亏损", "Closed Loss"),
                value: closedValue,
                valueColor: closedColor,
                subtitle: tr("总投入 − 总资产 − 持仓亏损", "Invested − Assets − Open Loss")
            )

            // Card 6: Total Loss = Total Invested - Total Assets
            let totalLossPending = !sum.netInvestedKnown || (sum.totalLossPending ?? false)
            let totalLossValue: String = {
                if !sum.netInvestedKnown { return tr("待补录", "Pending") }
                if sum.totalLossPending == true { return tr("待估值", "Pending") }
                return PortfolioFormat.amount(sum.totalLossCny)
            }()
            let totalLossColor: Color = {
                if !sum.netInvestedKnown { return .secondary }
                if totalLossPending { return .orange }
                return changeTint(sum.totalLossCny.map { -$0 }, upIsRed)
            }()
            let totalLossSub: String = {
                if let ret = sum.totalReturnPct {
                    return tr("总回报 ", "Return ") + PortfolioFormat.percent(ret, signed: true) + " · " + tr("总投入 − 总资产", "Invested − Assets")
                }
                return tr("总投入 − 当前总资产", "Total Invested − Total Assets")
            }()
            summaryCard(
                title: tr("总亏损", "Total Loss"),
                value: totalLossValue,
                valueColor: totalLossColor,
                subtitle: totalLossSub
            )
        }
    }

    private func summaryCard(title: String, value: String, valueColor: Color, subtitle: String, highlighted: Bool = false, action: (() -> Void)? = nil) -> some View {
        let card = VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 4) {
                Text(title).font(.caption).foregroundStyle(.secondary).lineLimit(1).minimumScaleFactor(0.75)
                if action != nil {
                    Image(systemName: "pencil").font(.caption2).foregroundStyle(.secondary)
                }
            }
            Text(value)
                .font(.system(size: 18, weight: .bold))
                .monospacedDigit()
                .foregroundStyle(valueColor)
                .lineLimit(1)
                .minimumScaleFactor(0.65)
            Text(subtitle)
                .font(.caption2)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .frame(maxWidth: .infinity, minHeight: 68, alignment: .leading)
        .padding(10)
        .background(
            highlighted ? Color.accentColor.opacity(0.11) : Color.secondary.opacity(0.08),
            in: RoundedRectangle(cornerRadius: 10)
        )
        if let action {
            return AnyView(Button(action: action) { card }.buttonStyle(.plain))
        }
        return AnyView(card)
    }

    // MARK: - Empty Onboarding

    private var emptyOnboarding: some View {
        VStack(spacing: 14) {
            Image(systemName: "chart.pie").font(.system(size: 36)).foregroundStyle(.tint)
            Text(tr("尚未建立持仓账本", "No Portfolio Ledger Yet"))
                .font(.headline)
            Text(tr("通用版从空账本开始。你可以一次导入期初持仓文件、手工录入已有持仓与余额，或从空账户入金并登记第一笔买入。",
                    "Starts with an empty ledger. Import your opening snapshot file, enter existing positions manually, or start with a cash deposit and record a buy."))
                .font(.callout)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 520)
            HStack(spacing: 10) {
                Button {
                    openImportFilePanel()
                } label: {
                    Label(tr("导入期初持仓文件…", "Import Opening File…"), systemImage: "doc.badge.plus")
                }
                .buttonStyle(.borderedProminent)

                Button {
                    activeSheet = .addOrTrade(mode: "opening", txType: "buy", account: "券商", market: "", code: "", name: "")
                } label: {
                    Label(tr("录入已有持仓 / 余额", "Enter Opening Holdings"), systemImage: "square.and.pencil")
                }

                Button {
                    activeSheet = .addOrTrade(mode: "tx", txType: "deposit", account: "券商", market: "", code: "", name: "")
                } label: {
                    Label(tr("从空账户入金开始", "Deposit Cash to Start"), systemImage: "banknote")
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding(24)
        .background(Color.secondary.opacity(0.05), in: RoundedRectangle(cornerRadius: 12))
    }

    private func accountBar(_ snap: PortfolioSnapshot) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(snap.accounts) { acc in
                    HStack(spacing: 6) {
                        Text(acc.account).font(.caption.bold())
                        Text(acc.totalAssetsCny.map { PortfolioFormat.amount($0) } ?? (tr("已估值 ", "Valued ") + PortfolioFormat.amount(acc.valuedTotalAssetsCny)))
                            .font(.caption.monospacedDigit())
                        if let w = acc.weightPct {
                            Text(PortfolioFormat.percent(w))
                                .font(.caption2.monospacedDigit())
                                .foregroundStyle(.secondary)
                        }
                    }
                    .padding(.horizontal, 9).padding(.vertical, 4)
                    .background(Color.secondary.opacity(0.08), in: Capsule())
                }
            }
        }
    }

    // MARK: - Holdings & Cash Table

    private func holdingsTable(_ snap: PortfolioSnapshot) -> some View {
        VStack(spacing: 0) {
            tableHeader
            Divider()
            ScrollView {
                LazyVStack(spacing: 0) {
                    ForEach(snap.positions) { pos in
                        positionRow(pos)
                            .background(selectedRowID == pos.id ? Color.accentColor.opacity(0.14) : Color.clear)
                            .contentShape(Rectangle())
                            .onTapGesture { selectedRowID = pos.id }
                            .contextMenu {
                                if !pos.symbol.isEmpty {
                                    Button(tr("买入", "Buy")) {
                                        activeSheet = .addOrTrade(mode: "tx", txType: "buy", account: pos.account, market: pos.market, code: pos.code, name: pos.name)
                                    }.disabled(!pos.sharesKnown)
                                    Button(tr("卖出", "Sell")) {
                                        activeSheet = .addOrTrade(mode: "tx", txType: "sell", account: pos.account, market: pos.market, code: pos.code, name: pos.name)
                                    }.disabled(!pos.canTrade)
                                }
                                Button(tr("补录 / 调整资料…", "Supplement / Edit…")) {
                                    let defaultTab: String = {
                                        if pos.valuationMode == "benchmark" { return "benchmark" }
                                        return pos.symbol.isEmpty ? "manual" : "shares"
                                    }()
                                    activeSheet = .supplement(position: pos, initialTab: defaultTab)
                                }
                                Divider()
                                Button(tr("删除标的…", "Delete Holding…"), role: .destructive) {
                                    requestDeletePosition(pos, in: snap)
                                }
                            }
                        Divider().opacity(0.45)
                    }
                    ForEach(snap.cashRows) { cash in
                        cashRow(cash)
                            .background(selectedRowID == cash.id ? Color.accentColor.opacity(0.14) : Color.clear)
                            .contentShape(Rectangle())
                            .onTapGesture { selectedRowID = cash.id }
                        Divider().opacity(0.45)
                    }
                    totalsFooterRow(snap)
                }
            }
        }
        .background(Color.secondary.opacity(0.04), in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(Color.secondary.opacity(0.16), lineWidth: 1))
    }

    private var tableHeader: some View {
        HStack(spacing: 8) {
            Text(tr("账户", "Account")).frame(width: 62, alignment: .leading)
            Text(tr("标的", "Asset")).frame(minWidth: 112, maxWidth: .infinity, alignment: .leading)
            Text(tr("代码", "Code")).frame(width: 66, alignment: .leading)
            Text(tr("数量", "Shares")).frame(width: 70, alignment: .trailing)
            Text(tr("最新价", "Price")).frame(width: 68, alignment: .trailing)
            Text(tr("行情涨跌", "Quote %")).frame(width: 68, alignment: .trailing)
            Text(tr("持仓总成本", "Total Cost")).frame(width: 92, alignment: .trailing)
            Text(tr("持仓市值", "Market Val")).frame(width: 92, alignment: .trailing)
            Text(tr("占总资产", "Weight")).frame(width: 62, alignment: .trailing)
            Text(tr("当前浮盈亏", "Unrealized")).frame(width: 92, alignment: .trailing)
            Text(tr("盈亏率", "Return %")).frame(width: 64, alignment: .trailing)
            Text(tr("状态", "Status")).frame(width: 98, alignment: .trailing)
        }
        .font(.caption.weight(.semibold))
        .foregroundStyle(.secondary)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(Color.secondary.opacity(0.08))
    }

    private func positionRow(_ pos: PositionSnapshot) -> some View {
        let pnlValue = pos.unrealizedCny ?? pos.unrealizedOrig
        let pnlText: String = {
            if pos.costCnyMissing { return tr("待补录", "Pending") }
            if let v = pos.unrealizedCny { return PortfolioFormat.amount(v, signed: true) }
            if let o = pos.unrealizedOrig { return "\(PortfolioFormat.amount(o, signed: true)) \(pos.currency)" }
            return "—"
        }()
        let costText: String = {
            if pos.costCnyMissing { return tr("待补录", "Pending") }
            if let c = pos.costCny { return PortfolioFormat.amount(c) }
            if let o = pos.costOrig { return "\(PortfolioFormat.amount(o)) \(pos.currency)" }
            return "—"
        }()
        let mvText: String = {
            if let mv = pos.marketValueCny { return PortfolioFormat.amount(mv) }
            if let o = pos.marketValueOrig { return "\(PortfolioFormat.amount(o)) \(pos.currency)" }
            return tr("待估值", "Pending")
        }()

        return HStack(spacing: 8) {
            Text(pos.account)
                .font(.callout)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .frame(width: 62, alignment: .leading)

            VStack(alignment: .leading, spacing: 1) {
                Text(pos.name).font(.callout.weight(.medium)).lineLimit(1)
                if pos.valuationMode == "benchmark", pos.symbol.isEmpty, let bs = pos.benchmarkSymbol, !bs.isEmpty {
                    let sessShort = pos.quoteSessionState.flatMap { st -> String? in
                        switch st {
                        case "overnight": return tr("夜盘", "Overnight")
                        case "pre_market": return tr("盘前", "Pre")
                        case "regular": return tr("盘中", "Regular")
                        case "post_market": return tr("盘后", "Post")
                        case "closed": return tr("休市", "Closed")
                        default: return nil
                        }
                    }
                    Text("\(pos.currency) · " + tr("跟踪 ", "Tracks ") + bs + (sessShort.map { " · \($0)" } ?? ""))
                        .font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                } else if pos.currency != "CNY" {
                    Text(pos.currency + (pos.market.isEmpty ? "" : " · \(pos.market)"))
                        .font(.caption2).foregroundStyle(.secondary)
                }
            }
            .frame(minWidth: 112, maxWidth: .infinity, alignment: .leading)

            Text(!pos.code.isEmpty ? pos.code : (pos.valuationMode == "benchmark" && pos.benchmarkSymbol?.isEmpty == false ? pos.benchmarkSymbol! : "—"))
                .font(.callout.monospacedDigit())
                .foregroundStyle(.secondary)
                .frame(width: 66, alignment: .leading)

            Text(pos.sharesText)
                .font(.callout.monospacedDigit())
                .foregroundStyle(pos.sharesKnown ? .primary : .secondary)
                .frame(width: 70, alignment: .trailing)

            Text(pos.latestPriceText)
                .font(.callout.monospacedDigit())
                .foregroundStyle(pos.latestPrice != nil ? .primary : .secondary)
                .frame(width: 68, alignment: .trailing)

            Text(PortfolioFormat.percent(pos.quoteChangePct, signed: true))
                .font(.callout.monospacedDigit())
                .foregroundStyle(changeTint(pos.quoteChangePct, upIsRed))
                .frame(width: 68, alignment: .trailing)

            VStack(alignment: .trailing, spacing: 1) {
                Text(costText)
                    .font(.callout.monospacedDigit())
                    .foregroundStyle(pos.costCnyMissing ? .orange : .primary)
                if pos.costSource == "inferred_snapshot" {
                    Text(tr("推算", "Inferred")).font(.caption2).foregroundStyle(.secondary)
                }
            }
            .frame(width: 92, alignment: .trailing)

            Text(mvText)
                .font(.callout.monospacedDigit())
                .foregroundStyle(pos.marketValueCny != nil ? Color.primary : Color.orange)
                .frame(width: 92, alignment: .trailing)

            Text(PortfolioFormat.percent(pos.weightPct))
                .font(.callout.monospacedDigit())
                .frame(width: 62, alignment: .trailing)

            Text(pnlText)
                .font(.callout.weight(.semibold).monospacedDigit())
                .foregroundStyle(pos.costCnyMissing ? .orange : changeTint(pnlValue, upIsRed))
                .frame(width: 92, alignment: .trailing)

            Text(PortfolioFormat.percent(pos.unrealizedPct, signed: true))
                .font(.callout.monospacedDigit())
                .foregroundStyle(changeTint(pos.unrealizedPct, upIsRed))
                .frame(width: 64, alignment: .trailing)

            statusBadge(pos)
                .frame(width: 98, alignment: .trailing)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
    }

    private func cashRow(_ cash: CashRowSnapshot) -> some View {
        HStack(spacing: 8) {
            Text(cash.account).font(.callout).foregroundStyle(.secondary).lineLimit(1).frame(width: 62, alignment: .leading)
            VStack(alignment: .leading, spacing: 1) {
                Text(cash.name).font(.callout.weight(.medium)).lineLimit(1)
                if cash.currency != "CNY" {
                    Text("\(cash.currency) \(PortfolioFormat.amount(cash.balanceOrig))")
                        .font(.caption2).foregroundStyle(.secondary).monospacedDigit()
                }
            }
            .frame(minWidth: 112, maxWidth: .infinity, alignment: .leading)
            Text("—").font(.callout).foregroundStyle(.secondary).frame(width: 66, alignment: .leading)
            Text("—").font(.callout).foregroundStyle(.secondary).frame(width: 70, alignment: .trailing)
            Text("—").font(.callout).foregroundStyle(.secondary).frame(width: 68, alignment: .trailing)
            Text("—").font(.callout).foregroundStyle(.secondary).frame(width: 68, alignment: .trailing)
            Text(cash.balanceCny.map { PortfolioFormat.amount($0) } ?? "—")
                .font(.callout.monospacedDigit()).foregroundStyle(.secondary)
                .frame(width: 92, alignment: .trailing)
            Text(cash.balanceCny.map { PortfolioFormat.amount($0) } ?? tr("待估值", "Pending"))
                .font(.callout.monospacedDigit())
                .foregroundStyle(cash.balanceCny != nil ? Color.primary : Color.orange)
                .frame(width: 92, alignment: .trailing)
            Text(PortfolioFormat.percent(cash.weightPct))
                .font(.callout.monospacedDigit())
                .frame(width: 62, alignment: .trailing)
            Text("0.00").font(.callout.monospacedDigit()).foregroundStyle(.secondary).frame(width: 92, alignment: .trailing)
            Text("—").font(.callout).foregroundStyle(.secondary).frame(width: 64, alignment: .trailing)
            Text(cash.status)
                .font(.caption2.weight(.medium))
                .padding(.horizontal, 6).padding(.vertical, 2)
                .background(Color.secondary.opacity(0.12), in: Capsule())
                .frame(width: 98, alignment: .trailing)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
    }

    private func totalsFooterRow(_ snap: PortfolioSnapshot) -> some View {
        let sum = snap.summary
        let totalWeight: Double? = (!sum.totalAssetsPending && (sum.totalAssetsCny ?? 0) > 0) ? 100.0 : nil
        return HStack(spacing: 8) {
            Text(tr("合计", "Total")).font(.callout.bold()).frame(width: 62, alignment: .leading)
            Text(tr("当前总资产（含现金）", "Total Assets (incl. cash)")).font(.callout.bold()).frame(minWidth: 112, maxWidth: .infinity, alignment: .leading)
            Text("—").frame(width: 66, alignment: .leading).foregroundStyle(.secondary)
            Text("—").frame(width: 70, alignment: .trailing).foregroundStyle(.secondary)
            Text("—").frame(width: 68, alignment: .trailing).foregroundStyle(.secondary)
            Text("—").frame(width: 68, alignment: .trailing).foregroundStyle(.secondary)
            Text(sum.reconcileCostCashCny.map { PortfolioFormat.amount($0) } ?? "—")
                .font(.callout.bold().monospacedDigit())
                .frame(width: 92, alignment: .trailing)
            Text(sum.totalAssetsPending ? tr("待估值", "Pending") : PortfolioFormat.amount(sum.totalAssetsCny))
                .font(.callout.bold().monospacedDigit())
                .foregroundStyle(sum.totalAssetsPending ? .orange : .primary)
                .frame(width: 92, alignment: .trailing)
            Text(PortfolioFormat.percent(totalWeight))
                .font(.callout.bold().monospacedDigit())
                .frame(width: 62, alignment: .trailing)
            Text(sum.unrealizedPending ? tr("待确认", "Pending") : PortfolioFormat.amount(sum.unrealizedPnlCny, signed: true))
                .font(.callout.bold().monospacedDigit())
                .foregroundStyle(sum.unrealizedPending ? .orange : changeTint(sum.unrealizedPnlCny, upIsRed))
                .frame(width: 92, alignment: .trailing)
            Text(PortfolioFormat.percent(sum.unrealizedReturnPct, signed: true))
                .font(.callout.bold().monospacedDigit())
                .foregroundStyle(changeTint(sum.unrealizedReturnPct, upIsRed))
                .frame(width: 64, alignment: .trailing)
            Text(sum.hasInferredSnapshotCost ? tr("含推算成本", "Incl. inferred") : "")
                .font(.caption2).foregroundStyle(.secondary)
                .frame(width: 98, alignment: .trailing)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .background(Color.secondary.opacity(0.08))
    }

    private func statusBadge(_ pos: PositionSnapshot) -> some View {
        let label: String
        let tint: Color
        if pos.valuationMode == "snapshot" {
            label = tr("快照待补", "Snapshot")
            tint = .orange
        } else if pos.valuationMode == "manual" {
            label = tr("手工估值", "Manual")
            tint = .blue
        } else if pos.valuationMode == "benchmark" {
            label = pos.quoteStatus == "cached" ? tr("基准(缓存)", "Bench(cache)") : tr("基准估算", "Benchmark")
            tint = .purple
        } else {
            switch pos.quoteStatus {
            case "fresh":
                label = tr("实时", "Live"); tint = .green
            case "delayed":
                label = tr("延迟", "Delayed"); tint = .orange
            case "closed_latest":
                label = tr("休市有效", "Closed"); tint = .secondary
            case "cached":
                label = tr("缓存估算", "Cached"); tint = .orange
            default:
                label = tr("缺失", "Missing"); tint = .red
            }
        }
        return Text(label)
            .font(.caption2.weight(.semibold))
            .padding(.horizontal, 7).padding(.vertical, 2)
            .background(tint.opacity(0.15), in: Capsule())
            .foregroundStyle(tint)
            .lineLimit(1)
    }

    // MARK: - Inspector Bar

    @ViewBuilder
    private func inspectorBar(_ snap: PortfolioSnapshot) -> some View {
        if let pos = snap.positions.first(where: { $0.id == selectedRowID }) ?? snap.positions.first {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 8) {
                        Text("\(pos.account) · \(pos.name)").font(.callout.bold())
                        if !pos.symbol.isEmpty {
                            Text(pos.symbol).font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                        } else if pos.valuationMode == "benchmark", let bs = pos.benchmarkSymbol, !bs.isEmpty {
                            Text(tr("跟踪 ", "Tracks ") + bs).font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                        }
                        Text("· \(pos.valuationLabel)").font(.caption).foregroundStyle(.secondary)
                        Text("· \(tr("成本来源", "Cost")): \(pos.costSourceLabel)").font(.caption).foregroundStyle(.secondary)
                    }
                    HStack(spacing: 12) {
                        if pos.currency != "CNY" {
                            Text(tr("原币成本 ", "Orig Cost ") + PortfolioFormat.amount(pos.costOrig) + " \(pos.currency)")
                            Text(tr("原币市值 ", "Orig MV ") + PortfolioFormat.amount(pos.marketValueOrig) + " \(pos.currency)")
                            Text(tr("原币盈亏 ", "Orig P&L ") + PortfolioFormat.amount(pos.unrealizedOrig, signed: true) + " \(pos.currency)")
                        }
                        if pos.hasPostOpeningBuy, let cum = pos.buyCumCny {
                            Text(tr("建账后累计买入(含费) ", "Cum. Buys ") + PortfolioFormat.amount(cum))
                        }
                        if let qt = pos.quoteTime, !qt.isEmpty {
                            Text(tr("源报价时间 ", "Quote Time ") + qt + (pos.quoteSource.map { " (\($0))" } ?? ""))
                        }
                        if let qs = pos.quoteSession, !qs.isEmpty {
                            Text(qs)
                        }
                        if let vt = pos.valuedAt, !vt.isEmpty, pos.valuationMode != "live" {
                            Text(tr("估值时间 ", "Valued At ") + vt)
                        }
                    }
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                }
                Spacer(minLength: 8)
                HStack(spacing: 6) {
                    if !pos.symbol.isEmpty {
                        Button(tr("买入", "Buy")) {
                            activeSheet = .addOrTrade(mode: "tx", txType: "buy", account: pos.account, market: pos.market, code: pos.code, name: pos.name)
                        }.disabled(!pos.sharesKnown)
                        Button(tr("卖出", "Sell")) {
                            activeSheet = .addOrTrade(mode: "tx", txType: "sell", account: pos.account, market: pos.market, code: pos.code, name: pos.name)
                        }.disabled(!pos.canTrade)
                    }
                    if pos.symbol.isEmpty {
                        Button(tr("更新手工估值", "Manual Value")) {
                            activeSheet = .supplement(position: pos, initialTab: "manual")
                        }
                        if !pos.sharesKnown {
                            Button(tr("基准跟踪", "Benchmark")) {
                                activeSheet = .supplement(position: pos, initialTab: "benchmark")
                            }
                        }
                        if pos.canSplit {
                            Button(tr("拆分明细", "Split")) {
                                activeSheet = .split(position: pos)
                            }
                        }
                    } else {
                        Button(pos.sharesKnown ? tr("校正资料", "Edit Opening") : tr("补录份额/成本", "Add Shares")) {
                            activeSheet = .supplement(position: pos, initialTab: "shares")
                        }
                        if !pos.sharesKnown {
                            Button(tr("基准估算", "Benchmark")) {
                                activeSheet = .supplement(position: pos, initialTab: "benchmark")
                            }
                        }
                    }
                    if pos.currency == "USD" && pos.costCnyMissing {
                        Button(tr("补录历史汇率", "Add Cost FX")) {
                            activeSheet = .supplement(position: pos, initialTab: "fx")
                        }
                    }
                    Button(role: .destructive) {
                        requestDeletePosition(pos, in: snap)
                    } label: {
                        Label(tr("删除", "Delete"), systemImage: "trash")
                    }
                }
                .controlSize(.small)
            }
            .padding(10)
            .background(Color.secondary.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        } else if let cash = snap.cashRows.first(where: { $0.id == selectedRowID }) {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 3) {
                    Text("\(cash.account) · \(cash.name) (\(cash.currency))").font(.callout.bold())
                    Text(tr("原币余额 ", "Balance ") + PortfolioFormat.amount(cash.balanceOrig) + " \(cash.currency)").font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                HStack(spacing: 6) {
                    Button(tr("入金", "Deposit")) {
                        activeSheet = .addOrTrade(mode: "tx", txType: "deposit", account: cash.account, market: "", code: "", name: "")
                    }
                    Button(tr("出金", "Withdraw")) {
                        activeSheet = .addOrTrade(mode: "tx", txType: "withdraw", account: cash.account, market: "", code: "", name: "")
                    }
                    Button(tr("内部换汇", "FX Transfer")) {
                        activeSheet = .addOrTrade(mode: "tx", txType: "fx_transfer", account: cash.account, market: "", code: "", name: "")
                    }
                }.controlSize(.small)
            }
            .padding(10)
            .background(Color.secondary.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        }
    }

    // MARK: - Sheet Builder

    @ViewBuilder
    private func sheetContent(_ sheet: PortfolioSheet) -> some View {
        switch sheet {
        case .addOrTrade(let mode, let txType, let account, let market, let code, let name):
            AddOrTradeSheet(
                feed: feed, english: english, upIsRed: upIsRed,
                accounts: feed.portfolio?.accounts.map(\.account) ?? ["券商", "支付宝"],
                initialMode: mode, initialTxType: txType, initialAccount: account,
                initialMarket: market, initialCode: code, initialName: name,
                currentFX: feed.portfolio?.fx?.rate,
                onDone: { activeSheet = nil }
            )
        case .importPreview(let path, let preview):
            ImportPreviewSheet(
                feed: feed, english: english, path: path, preview: preview,
                onDone: { msg in
                    activeSheet = nil
                    bannerMessage = msg
                    bannerError = nil
                }
            )
        case .supplement(let pos, let tab):
            SupplementPositionSheet(
                feed: feed, english: english, position: pos, initialTab: tab,
                onDone: { activeSheet = nil }
            )
        case .split(let pos):
            SplitManualSheet(
                feed: feed, english: english, position: pos,
                onDone: { activeSheet = nil }
            )
        case .netInvested(let known, let amount):
            NetInvestedSheet(
                feed: feed, english: english, initialKnown: known, initialAmount: amount,
                onDone: { activeSheet = nil }
            )
        case .ledger:
            LedgerSheet(
                feed: feed, english: english, upIsRed: upIsRed,
                onEdit: { tx in activeSheet = .editTx(tx: tx) },
                onClose: { activeSheet = nil }
            )
        case .editTx(let tx):
            EditTransactionSheet(
                feed: feed, english: english, upIsRed: upIsRed, tx: tx,
                onDone: { activeSheet = .ledger }
            )
        case .aiSummary:
            PortfolioAISheet(
                store: aiStore, english: english, upIsRed: upIsRed,
                onClose: { activeSheet = nil }
            )
        }
    }

    private func requestDeletePosition(_ pos: PositionSnapshot, in snap: PortfolioSnapshot) {
        let hasTrades = (snap.transactions ?? []).contains { tx in
            tx.account == pos.account &&
            (tx.type == "buy" || tx.type == "sell") &&
            ((!pos.symbol.isEmpty && tx.symbol == pos.symbol) || tx.name == pos.name)
        }
        pendingDeleteHasTrades = hasTrades
        pendingDeletePosition = pos
    }

    private func executeDeletePosition(_ pos: PositionSnapshot, deleteTrades: Bool) async {
        bannerError = nil
        do {
            let rep = try await feed.portfolioCall("portfolio_delete_position", payload: [
                "positionId": pos.id,
                "account": pos.account,
                "symbolKey": pos.symbolKey,
                "deleteTrades": deleteTrades
            ])
            if rep.ok {
                if selectedRowID == pos.id { selectedRowID = nil }
                bannerMessage = tr("已删除标的: ", "Deleted holding: ") + pos.name
            } else {
                bannerError = rep.error ?? tr("删除标的失败", "Failed to delete holding")
            }
        } catch {
            bannerError = error.localizedDescription
        }
    }

    // MARK: - Open / Save Panels

    private func openImportFilePanel() {
        let panel = NSOpenPanel()
        panel.title = tr("选择期初持仓 JSON 文件", "Choose Opening Portfolio JSON")
        panel.allowedContentTypes = [.json]
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        let runHandler: (NSApplication.ModalResponse) -> Void = { response in
            guard response == .OK, let url = panel.url else { return }
            Task {
                do {
                    let rep = try await feed.portfolioCall("portfolio_preview_import", payload: ["path": url.path])
                    if rep.ok, let prev = rep.importPreview {
                        activeSheet = .importPreview(path: url.path, preview: prev)
                    } else {
                        bannerError = rep.error ?? tr("导入预览失败", "Import preview failed")
                    }
                } catch {
                    bannerError = error.localizedDescription
                }
            }
        }
        if let win = hostWindow() {
            panel.beginSheetModal(for: win, completionHandler: runHandler)
        } else {
            runHandler(panel.runModal())
        }
    }

    private func startExport(_ snap: PortfolioSnapshot) {
        exporting = true
        bannerError = nil
        bannerMessage = nil
        exportedFileURL = nil
        let frozenID = snap.snapshotId
        let suggestedName = PortfolioFormat.suggestedExportFilename(valuedAt: snap.valuedAt)
        Task {
            do {
                let pinRep = try await feed.portfolioCall("portfolio_pin_export", value: frozenID)
                guard pinRep.ok else {
                    exporting = false
                    bannerError = pinRep.error ?? tr("无法冻结导出快照", "Failed to freeze snapshot")
                    return
                }
                let panel = NSSavePanel()
                panel.title = tr("导出持仓 Excel 工作簿", "Export Portfolio Workbook")
                if let xlsxType = UTType(filenameExtension: "xlsx") {
                    panel.allowedContentTypes = [xlsxType]
                }
                panel.nameFieldStringValue = suggestedName
                panel.canCreateDirectories = true
                let handleSave: (NSApplication.ModalResponse) -> Void = { response in
                    guard response == .OK, let url = panel.url else {
                        exporting = false
                        Task { _ = try? await feed.portfolioCall("portfolio_discard_export", value: frozenID) }
                        return
                    }
                    Task {
                        do {
                            let writeRep = try await feed.portfolioCall("portfolio_write_export", payload: [
                                "snapshotId": frozenID,
                                "path": url.path
                            ])
                            exporting = false
                            if writeRep.ok {
                                exportedFileURL = url
                                bannerMessage = tr("已导出 Excel: ", "Exported Excel: ") + url.lastPathComponent
                            } else {
                                bannerError = writeRep.error ?? tr("导出 Excel 失败", "Excel export failed")
                            }
                        } catch {
                            exporting = false
                            bannerError = error.localizedDescription
                        }
                    }
                }
                if let win = hostWindow() {
                    panel.beginSheetModal(for: win, completionHandler: handleSave)
                } else {
                    handleSave(panel.runModal())
                }
            } catch {
                exporting = false
                bannerError = error.localizedDescription
            }
        }
    }
}
