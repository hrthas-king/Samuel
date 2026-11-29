import SwiftUI

private func nowTimestampText() -> String {
    let df = DateFormatter()
    df.locale = Locale(identifier: "en_US_POSIX")
    df.dateFormat = "yyyy-MM-dd HH:mm:ss"
    return df.string(from: Date())
}

// MARK: - 1. Add / Trade / Opening Sheet

@MainActor
struct AddOrTradeSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let upIsRed: Bool
    let accounts: [String]
    let initialMode: String
    let initialTxType: String
    let initialAccount: String
    let initialMarket: String
    let initialCode: String
    let initialName: String
    let currentFX: Double?
    let onDone: () -> Void

    @ViewState private var mode: String
    @ViewState private var txType: String
    @ViewState private var account: String
    @ViewState private var market: String
    @ViewState private var code: String
    @ViewState private var name: String
    @ViewState private var currency: String
    @ViewState private var quantity = ""
    @ViewState private var price = ""
    @ViewState private var fee = "0"
    @ViewState private var amount = ""
    @ViewState private var toCurrency = "USD"
    @ViewState private var toAmount = ""
    @ViewState private var fxRate: String
    @ViewState private var occurredAt = nowTimestampText()
    @ViewState private var note = ""

    // Opening-mode specific fields
    @ViewState private var openStyle = "shares" // "shares" | "snapshot"
    @ViewState private var openCostMode = "total" // "total" | "avg"
    @ViewState private var openCost = ""
    @ViewState private var openSnapshotMV = ""
    @ViewState private var openSnapshotPnL = ""
    @ViewState private var openCashAmount = ""
    @ViewState private var openCashCurrency = "CNY"
    @ViewState private var openSetNet = false
    @ViewState private var openNetKnown = true
    @ViewState private var openNetAmount = ""

    @ViewState private var txID = UUID().uuidString
    @ViewState private var lookupInfo: LookupResult?
    @ViewState private var lookingUp = false
    @ViewState private var preview: MutationPreview?
    @ViewState private var errorMessage = ""
    @ViewState private var busy = false

    init(feed: Feed, english: Bool, upIsRed: Bool, accounts: [String],
         initialMode: String, initialTxType: String, initialAccount: String,
         initialMarket: String, initialCode: String, initialName: String,
         currentFX: Double?, onDone: @escaping () -> Void) {
        self.feed = feed
        self.english = english
        self.upIsRed = upIsRed
        self.accounts = accounts
        self.initialMode = initialMode
        self.initialTxType = initialTxType
        self.initialAccount = initialAccount
        self.initialMarket = initialMarket
        self.initialCode = initialCode
        self.initialName = initialName
        self.currentFX = currentFX
        self.onDone = onDone
        _mode = ViewState(initialValue: initialMode)
        _txType = ViewState(initialValue: initialTxType)
        _account = ViewState(initialValue: initialAccount.isEmpty ? "券商" : initialAccount)
        _market = ViewState(initialValue: initialMarket)
        _code = ViewState(initialValue: initialCode)
        _name = ViewState(initialValue: initialName)
        _currency = ViewState(initialValue: initialMarket == "US" ? "USD" : "CNY")
        _fxRate = ViewState(initialValue: currentFX.map { String(format: "%.4f", $0) } ?? "")
    }

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(tr("添加持仓／记交易", "Add Position / Record Trade")).font(.headline)
                Spacer()
                Button(tr("关闭", "Close"), action: onDone)
            }

            Picker("", selection: $mode) {
                Text(tr("记交易 (出入金 / 买卖 / 换汇)", "Transaction (Cash / Trade / FX)")).tag("tx")
                Text(tr("期初建账 (已有持仓 / 余额)", "Opening Position / Balance")).tag("opening")
            }
            .pickerStyle(.segmented)

            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    accountField
                    if mode == "tx" {
                        txForm
                    } else {
                        openingForm
                    }
                    if !errorMessage.isEmpty {
                        Text(errorMessage).font(.callout).foregroundStyle(.red)
                    }
                }
                .padding(.vertical, 4)
            }

            HStack {
                if mode == "tx" {
                    Button(tr("预览变化", "Preview")) { Task { await runPreview() } }
                        .disabled(busy)
                }
                Spacer()
                Button(tr("取消", "Cancel"), action: onDone).disabled(busy)
                Button(mode == "tx" ? tr("确认记账", "Submit") : tr("保存期初建账", "Save Opening")) {
                    Task { await submit() }
                }
                .buttonStyle(.borderedProminent)
                .disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 560, height: 560)
    }

    private var accountField: some View {
        HStack(spacing: 8) {
            Text(tr("账户", "Account")).frame(width: 90, alignment: .leading).font(.callout)
            TextField(tr("例如：券商 / 支付宝", "e.g. Broker / Alipay"), text: $account)
            if !accounts.isEmpty {
                Menu(tr("选择", "Pick")) {
                    ForEach(accounts, id: \.self) { acc in
                        Button(acc) { account = acc }
                    }
                }.fixedSize()
            }
        }
    }

    private var txForm: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(tr("交易类型", "Type")).frame(width: 90, alignment: .leading).font(.callout)
                Picker("", selection: $txType) {
                    Text(tr("买入", "Buy")).tag("buy")
                    Text(tr("卖出", "Sell")).tag("sell")
                    Text(tr("入金", "Deposit")).tag("deposit")
                    Text(tr("出金", "Withdraw")).tag("withdraw")
                    Text(tr("内部换汇", "FX Transfer")).tag("fx_transfer")
                }
                .labelsHidden()
                .onChange(of: txType) { _ in
                    preview = nil
                    errorMessage = ""
                    txID = UUID().uuidString
                }
            }

            if txType == "buy" || txType == "sell" {
                symbolRow(allowManual: false)
                HStack {
                    Text(tr("数量 (股/份)", "Quantity")).frame(width: 90, alignment: .leading).font(.callout)
                    TextField("1000", text: $quantity)
                    Text(tr("成交单价", "Price")).font(.callout)
                    TextField("2.000", text: $price)
                }
                HStack {
                    Text(tr("手续费", "Fee")).frame(width: 90, alignment: .leading).font(.callout)
                    TextField("0", text: $fee)
                    Text(tr("币种", "Currency")).font(.callout)
                    Text(currency).font(.callout.bold()).frame(width: 44)
                }
                if currency == "USD" {
                    fxRow
                }
            } else if txType == "deposit" || txType == "withdraw" {
                HStack {
                    Text(tr("币种", "Currency")).frame(width: 90, alignment: .leading).font(.callout)
                    Picker("", selection: $currency) {
                        Text("CNY").tag("CNY")
                        Text("USD").tag("USD")
                    }.pickerStyle(.segmented).frame(width: 140)
                    Spacer()
                }
                HStack {
                    Text(tr("金额", "Amount")).frame(width: 90, alignment: .leading).font(.callout)
                    TextField("10000.00", text: $amount)
                }
                if currency == "USD" {
                    fxRow
                }
            } else if txType == "fx_transfer" {
                HStack {
                    Text(tr("卖出币种", "From")).frame(width: 90, alignment: .leading).font(.callout)
                    Picker("", selection: $currency) {
                        Text("CNY").tag("CNY")
                        Text("USD").tag("USD")
                    }.pickerStyle(.segmented).frame(width: 140)
                    .onChange(of: currency) { newVal in
                        toCurrency = newVal == "CNY" ? "USD" : "CNY"
                    }
                    TextField(tr("卖出金额", "From amount"), text: $amount)
                }
                HStack {
                    Text(tr("买入币种", "To")).frame(width: 90, alignment: .leading).font(.callout)
                    Text(toCurrency).font(.callout.bold()).frame(width: 140, alignment: .leading)
                    TextField(tr("买入金额", "To amount"), text: $toAmount)
                }
                HStack {
                    Text(tr("手续费", "Fee")).frame(width: 90, alignment: .leading).font(.callout)
                    TextField("0", text: $fee)
                }
            }

            HStack {
                Text(tr("日期时间", "Date & Time")).frame(width: 90, alignment: .leading).font(.callout)
                TextField("YYYY-MM-DD HH:MM:SS", text: $occurredAt)
                Button(tr("现在", "Now")) { occurredAt = nowTimestampText() }.controlSize(.small)
            }
            HStack {
                Text(tr("备注", "Note")).frame(width: 90, alignment: .leading).font(.callout)
                TextField(tr("可选", "Optional"), text: $note)
            }

            if let p = preview {
                previewCard(p)
            }
        }
    }

    private var openingForm: some View {
        VStack(alignment: .leading, spacing: 10) {
            GroupBox(tr("期初净投入与期初现金（可选）", "Opening Net Invested & Cash (Optional)")) {
                VStack(alignment: .leading, spacing: 8) {
                    Toggle(tr("设置期初累计净投入", "Set opening net invested"), isOn: $openSetNet)
                    if openSetNet {
                        HStack {
                            Toggle(tr("已知累计净投入", "Known amount"), isOn: $openNetKnown)
                            if openNetKnown {
                                TextField(tr("人民币总净投入", "Net invested CNY"), text: $openNetAmount)
                            } else {
                                Text(tr("将显示为「待补录」", "Will show as Pending")).font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                    HStack {
                        Text(tr("期初现金", "Opening Cash")).frame(width: 82, alignment: .leading).font(.callout)
                        Picker("", selection: $openCashCurrency) {
                            Text("CNY").tag("CNY")
                            Text("USD").tag("USD")
                        }.pickerStyle(.segmented).frame(width: 120)
                        TextField(tr("留空则不新增现金", "Leave blank to skip"), text: $openCashAmount)
                    }
                }.padding(6)
            }

            GroupBox(tr("期初持仓（可选）", "Opening Holding (Optional)")) {
                VStack(alignment: .leading, spacing: 8) {
                    Picker(tr("录入方式", "Entry Mode"), selection: $openStyle) {
                        Text(tr("已知份额与成本", "Known Shares & Cost")).tag("shares")
                        Text(tr("仅有市值与浮盈亏 (快照)", "Snapshot MV & P&L")).tag("snapshot")
                    }.pickerStyle(.segmented)

                    symbolRow(allowManual: openStyle == "snapshot")

                    if openStyle == "shares" {
                        HStack {
                            Text(tr("持有数量", "Shares")).frame(width: 90, alignment: .leading).font(.callout)
                            TextField("10000", text: $quantity)
                        }
                        HStack {
                            Picker("", selection: $openCostMode) {
                                Text(tr("剩余总成本", "Total Cost")).tag("total")
                                Text(tr("含费均价", "Avg Cost")).tag("avg")
                            }.labelsHidden().frame(width: 110)
                            TextField(openCostMode == "total" ? "20010.00" : "2.001", text: $openCost)
                            Text(currency).font(.caption).foregroundStyle(.secondary)
                        }
                        if currency == "USD" {
                            fxRow
                        }
                    } else {
                        HStack {
                            Text(tr("当前市值", "Market Val")).frame(width: 90, alignment: .leading).font(.callout)
                            TextField("25000.00", text: $openSnapshotMV)
                        }
                        HStack {
                            Text(tr("在手浮盈亏", "Unrealized")).frame(width: 90, alignment: .leading).font(.callout)
                            TextField(tr("可选，用于推算成本，如 -1500.00", "Optional, e.g. -1500.00"), text: $openSnapshotPnL)
                        }
                    }
                }.padding(6)
            }
        }
    }

    private func symbolRow(allowManual: Bool) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(tr("市场与代码", "Market/Code")).frame(width: 90, alignment: .leading).font(.callout)
                Picker("", selection: $market) {
                    Text(tr("自动识别", "Auto")).tag("")
                    Text(tr("沪市 SSE", "SSE")).tag("SSE")
                    Text(tr("深市 SZSE", "SZSE")).tag("SZSE")
                    Text(tr("北交所 BSE", "BSE")).tag("BSE")
                    Text(tr("美股 US", "US")).tag("US")
                    if allowManual {
                        Text(tr("无代码手工", "Manual")).tag("MANUAL")
                    }
                }
                .labelsHidden()
                .frame(width: 110)
                .onChange(of: market) { newM in
                    if newM == "US" { currency = "USD" }
                    else if newM != "" { currency = "CNY" }
                }
                TextField(tr("代码，如 159632 / 000001 / AAPL", "e.g. 159632 / 000001 / AAPL"), text: $code)
                    .disabled(market == "MANUAL")
                Button {
                    Task { await lookupSymbol() }
                } label: {
                    if lookingUp { ProgressView().controlSize(.small) }
                    else { Text(tr("识别", "Lookup")) }
                }
                .disabled(lookingUp || market == "MANUAL" || code.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            HStack {
                Text(tr("标的名称", "Name")).frame(width: 90, alignment: .leading).font(.callout)
                TextField(tr("自动填充或手工填写", "Auto-filled or custom"), text: $name)
            }
            if let info = lookupInfo {
                HStack(spacing: 8) {
                    Text("\(info.symbol) · \(info.name) · \(info.currency)")
                    if let p = info.price {
                        Text(tr("最新价 ", "Last ") + PortfolioFormat.price(p, decimals: info.decimals))
                    }
                    if let err = info.err, !err.isEmpty {
                        Text(err).foregroundStyle(.orange)
                    }
                }.font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    private var fxRow: some View {
        HStack {
            Text(tr("汇率 (1 USD=)", "FX (1 USD=)")).frame(width: 90, alignment: .leading).font(.callout)
            TextField("7.2000", text: $fxRate)
            if let cur = currentFX {
                Button(String(format: tr("用现汇 %.4f", "Use %.4f"), cur)) {
                    fxRate = String(format: "%.4f", cur)
                }.controlSize(.small)
            }
        }
    }

    private func previewCard(_ p: MutationPreview) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            if p.valid {
                Text(tr("记账变化预览", "Preview Changes")).font(.caption.bold()).foregroundStyle(.tint)
                HStack {
                    Text(tr("现金 (\(p.currency))", "Cash (\(p.currency))"))
                    Spacer()
                    Text("\(PortfolioFormat.amount(p.cashBefore)) → \(PortfolioFormat.amount(p.cashAfter)) (\(PortfolioFormat.amount(p.cashDelta, signed: true)))")
                        .monospacedDigit()
                }.font(.caption)
                if let toCur = p.toCurrency, let tb = p.toCashBefore, let ta = p.toCashAfter, let td = p.toCashDelta {
                    HStack {
                        Text(tr("买入币种 (\(toCur))", "To Cash (\(toCur))"))
                        Spacer()
                        Text("\(PortfolioFormat.amount(tb)) → \(PortfolioFormat.amount(ta)) (\(PortfolioFormat.amount(td, signed: true)))")
                            .monospacedDigit()
                    }.font(.caption)
                }
                if let sb = p.sharesBefore, let sa = p.sharesAfter, let sd = p.sharesDelta {
                    HStack {
                        Text(tr("持仓数量", "Shares"))
                        Spacer()
                        Text("\(PortfolioFormat.shares(sb)) → \(PortfolioFormat.shares(sa)) (\(sd >= 0 ? "+" : "")\(PortfolioFormat.shares(sd)))")
                            .monospacedDigit()
                    }.font(.caption)
                }
                if let cb = p.costBefore, let ca = p.costAfter {
                    HStack {
                        Text(tr("持仓成本", "Cost"))
                        Spacer()
                        Text("\(PortfolioFormat.amount(cb)) → \(PortfolioFormat.amount(ca))")
                            .monospacedDigit()
                    }.font(.caption)
                }
                if let rp = p.realizedPnlOrig {
                    HStack {
                        Text(tr("本笔已实现盈亏", "Realized P&L"))
                        Spacer()
                        Text(PortfolioFormat.amount(rp, signed: true) + " \(p.currency)")
                            .monospacedDigit()
                            .foregroundStyle(changeTint(rp, upIsRed))
                    }.font(.caption)
                }
            } else {
                Text(p.error ?? tr("校验未通过", "Validation failed")).font(.callout).foregroundStyle(.red)
            }
        }
        .padding(10)
        .background(p.valid ? Color.accentColor.opacity(0.08) : Color.red.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
    }

    private func lookupSymbol() async {
        lookingUp = true
        defer { lookingUp = false }
        do {
            let rep = try await feed.portfolioCall("portfolio_lookup", payload: ["market": market, "code": code])
            if let info = rep.lookup {
                lookupInfo = info
                if name.trimmingCharacters(in: .whitespaces).isEmpty || name == code {
                    name = info.name
                }
                currency = info.currency
                if market.isEmpty { market = info.market }
                code = info.code
                if let p = info.price, price.isEmpty {
                    price = String(format: "%.*f", info.decimals, p)
                }
                if let fx = info.fxRate, fxRate.isEmpty {
                    fxRate = String(format: "%.4f", fx)
                }
                errorMessage = ""
            } else {
                errorMessage = rep.error ?? tr("未识别到标的", "Symbol not recognized")
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func buildTxPayload() -> [String: Any] {
        var payload: [String: Any] = [
            "id": txID,
            "type": txType,
            "account": account,
            "occurred_at": occurredAt,
            "market": market,
            "code": code,
            "name": name,
            "currency": currency,
            "quantity": quantity,
            "price": price,
            "fee": fee,
            "amount": amount,
            "fx_rate": fxRate,
            "to_currency": toCurrency,
            "to_amount": toAmount,
            "note": note,
        ]
        if let info = lookupInfo, !info.symbol.isEmpty {
            payload["symbol"] = info.symbol
        }
        return payload
    }

    private func runPreview() async {
        errorMessage = ""
        do {
            let rep = try await feed.portfolioCall("portfolio_preview_tx", payload: buildTxPayload())
            preview = rep.txPreview
            if let err = rep.error, !err.isEmpty, rep.txPreview == nil {
                errorMessage = err
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func submit() async {
        busy = true
        errorMessage = ""
        defer { busy = false }
        do {
            if mode == "tx" {
                let rep = try await feed.portfolioCall("portfolio_submit_tx", payload: buildTxPayload())
                if rep.ok {
                    txID = UUID().uuidString
                    onDone()
                } else {
                    errorMessage = rep.error ?? tr("记账失败", "Transaction failed")
                }
            } else {
                let hasPos = !code.trimmingCharacters(in: .whitespaces).isEmpty ||
                    (market == "MANUAL" && !name.trimmingCharacters(in: .whitespaces).isEmpty) ||
                    !openSnapshotMV.trimmingCharacters(in: .whitespaces).isEmpty
                var req: [String: Any] = [
                    "account": account,
                    "setNetInvested": openSetNet,
                    "netInvestedKnown": openNetKnown,
                    "netInvestedCny": openNetAmount,
                    "cashCurrency": openCashCurrency,
                    "cashAmount": openCashAmount,
                    "addPosition": hasPos,
                    "name": name,
                    "market": market,
                    "code": code,
                    "note": note,
                ]
                if openStyle == "shares" {
                    req["shares"] = quantity
                    if openCostMode == "total" { req["costOrig"] = openCost }
                    else { req["avgCostOrig"] = openCost }
                    req["costFxRate"] = fxRate
                } else {
                    req["snapshotMarketValue"] = openSnapshotMV
                    req["snapshotUnrealizedPnl"] = openSnapshotPnL
                }
                let rep = try await feed.portfolioCall("portfolio_add_opening", payload: req)
                if rep.ok {
                    onDone()
                } else {
                    errorMessage = rep.error ?? tr("期初录入失败", "Failed to save opening")
                }
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

// MARK: - 2. Import Preview Sheet

@MainActor
struct ImportPreviewSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let path: String
    let preview: ImportPreview
    let onDone: (String) -> Void

    @ViewState private var busy = false
    @ViewState private var errorMessage = ""

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(tr("期初导入核对预览", "Opening Snapshot Import Preview")).font(.headline)
                Spacer()
                Text(URL(fileURLWithPath: path).lastPathComponent).font(.caption).foregroundStyle(.secondary)
            }

            HStack(spacing: 12) {
                statBox(tr("持仓市值", "Holdings MV"), PortfolioFormat.amount(preview.positionsMv))
                statBox(tr("现金", "Cash"), PortfolioFormat.amount(preview.cashTotal))
                statBox(tr("当前总资产", "Total Assets"), PortfolioFormat.amount(preview.totalAssets))
                statBox(tr("在手浮盈亏", "Unrealized P&L"), PortfolioFormat.amount(preview.unrealizedPnl, signed: true))
                statBox(tr("持仓推算成本", "Inferred Cost"), PortfolioFormat.amount(preview.inferredCostTotal))
                statBox(tr("含现金对账", "Cost + Cash"), PortfolioFormat.amount(preview.reconcileCostCash))
            }

            HStack(spacing: 8) {
                Text(tr("期初净投入: ", "Opening Net Invested: ") + preview.netInvestedText).font(.caption).foregroundStyle(.secondary)
                if preview.sameBatchAlready {
                    Text(tr("· 同一批次已导入，不会重复新增记录", "· Same batch already imported; idempotent"))
                        .font(.caption).foregroundStyle(.orange)
                }
                if preview.hasExistingHistory {
                    Text(tr("· 已有交易流水：确认后将保留既有流水并核对差异", "· Existing ledger history will be preserved"))
                        .font(.caption).foregroundStyle(.orange)
                }
            }

            if let diffs = preview.diffs {
                ScrollView {
                    LazyVStack(spacing: 4) {
                        ForEach(diffs) { d in
                            HStack(spacing: 8) {
                                Text(d.account).frame(width: 60, alignment: .leading).foregroundStyle(.secondary)
                                Text(d.rowType).frame(width: 38, alignment: .leading).foregroundStyle(.secondary)
                                Text(d.name).frame(width: 130, alignment: .leading).lineLimit(1)
                                Text(d.code.isEmpty ? "—" : d.code).frame(width: 62, alignment: .leading).monospacedDigit()
                                Text(d.status).frame(width: 66, alignment: .leading)
                                    .foregroundStyle(d.status == "added" ? .green : (d.status == "updated" ? .orange : .secondary))
                                Text(d.incoming).frame(maxWidth: .infinity, alignment: .trailing).monospacedDigit()
                            }
                            .font(.caption)
                            .padding(.vertical, 3)
                            Divider()
                        }
                    }
                }
                .padding(8)
                .background(Color.secondary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
            }

            if !errorMessage.isEmpty {
                Text(errorMessage).font(.callout).foregroundStyle(.red)
            }

            HStack {
                Spacer()
                Button(tr("取消", "Cancel")) { onDone("") }.disabled(busy)
                Button(tr("确认导入", "Confirm Import")) {
                    Task { await applyImport() }
                }
                .buttonStyle(.borderedProminent)
                .disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 640, height: 480)
    }

    private func statBox(_ title: String, _ val: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).font(.caption2).foregroundStyle(.secondary)
            Text(val).font(.callout.bold().monospacedDigit())
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(8)
        .background(Color.secondary.opacity(0.08), in: RoundedRectangle(cornerRadius: 6))
    }

    private func applyImport() async {
        busy = true
        defer { busy = false }
        do {
            let rep = try await feed.portfolioCall("portfolio_apply_import", payload: [
                "path": path,
                "confirmIfExisting": true
            ])
            if rep.ok {
                onDone(tr("期初持仓导入完成", "Opening portfolio imported"))
            } else {
                errorMessage = rep.error ?? tr("导入失败", "Import failed")
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

// MARK: - 3. Supplement / Manual Valuation / Benchmark / Cost FX Sheet

@MainActor
struct SupplementPositionSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let position: PositionSnapshot
    let initialTab: String
    let onDone: () -> Void

    @ViewState private var tab: String
    @ViewState private var shares: String
    @ViewState private var overrideCost = false
    @ViewState private var costMode = "total"
    @ViewState private var costValue: String
    @ViewState private var linkCode = ""
    @ViewState private var linkMarket = ""
    @ViewState private var manualMV: String
    @ViewState private var manualDate = nowTimestampText()
    @ViewState private var benchSymbol: String
    @ViewState private var benchMV: String
    @ViewState private var benchPrice: String
    @ViewState private var benchTime: String
    @ViewState private var benchConfirmed: Bool
    @ViewState private var benchLookupInfo: LookupResult?
    @ViewState private var benchLookingUp = false
    @ViewState private var costFXRate: String
    @ViewState private var costCNYInput = ""
    @ViewState private var note = ""
    @ViewState private var errorMessage = ""
    @ViewState private var busy = false

    init(feed: Feed, english: Bool, position: PositionSnapshot, initialTab: String, onDone: @escaping () -> Void) {
        self.feed = feed
        self.english = english
        self.position = position
        self.initialTab = initialTab
        self.onDone = onDone
        _tab = ViewState(initialValue: initialTab)
        _shares = ViewState(initialValue: position.shares.map { PortfolioFormat.shares($0).replacingOccurrences(of: ",", with: "") } ?? "")
        _costValue = ViewState(initialValue: position.costOrig.map { String(format: "%.2f", $0) } ?? "")
        _manualMV = ViewState(initialValue: position.marketValueOrig.map { String(format: "%.2f", $0) } ?? "")
        let initialBenchSym = (position.benchmarkSymbol?.isEmpty == false ? position.benchmarkSymbol : nil)
            ?? (position.symbol.isEmpty ? "" : position.symbol)
        _benchSymbol = ViewState(initialValue: initialBenchSym)
        _benchMV = ViewState(initialValue: (position.benchmarkMarketValue?.isEmpty == false ? position.benchmarkMarketValue : nil) ?? (position.marketValueOrig.map { String(format: "%.2f", $0) } ?? ""))
        _benchPrice = ViewState(initialValue: (position.benchmarkPrice?.isEmpty == false ? position.benchmarkPrice : nil) ?? (position.latestPrice.map { String(format: "%.*f", position.decimals, $0) } ?? ""))
        let initialBenchTime = (position.benchmarkTime?.isEmpty == false ? position.benchmarkTime : nil) ?? nowTimestampText()
        _benchTime = ViewState(initialValue: initialBenchTime)
        _benchConfirmed = ViewState(initialValue: position.valuationMode == "benchmark")
        _costFXRate = ViewState(initialValue: position.costFxRate ?? "")
    }

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("\(position.account) · \(position.name)").font(.headline)
                Spacer()
                Button(tr("关闭", "Close"), action: onDone)
            }

            Picker("", selection: $tab) {
                if !position.symbol.isEmpty || position.sharesKnown {
                    Text(tr("补录份额/成本", "Shares & Cost")).tag("shares")
                    if !position.sharesKnown {
                        Text(tr("基准跟踪估算", "Benchmark")).tag("benchmark")
                    }
                }
                if position.symbol.isEmpty {
                    Text(tr("更新手工估值", "Manual Value")).tag("manual")
                    if !position.sharesKnown {
                        Text(tr("基准跟踪估算", "Benchmark")).tag("benchmark")
                    }
                    Text(tr("关联基金/股票代码", "Link Symbol")).tag("shares")
                }
                if position.currency == "USD" {
                    Text(tr("补录历史汇率", "Cost FX")).tag("fx")
                }
            }
            .pickerStyle(.segmented)

            if tab == "manual" {
                VStack(alignment: .leading, spacing: 8) {
                    Text(tr("直接更新该无代码持仓的当前市值，不改动成本与现金。", "Update manual market value without changing cost or cash."))
                        .font(.caption).foregroundStyle(.secondary)
                    if position.valuationMode == "benchmark" {
                        Text(tr("当前正在使用「基准跟踪」；保存手工估值后将切换回静态手工估值（可在「基准跟踪」重新开启）。",
                                "Currently tracking a benchmark; saving a manual value switches back to manual valuation until you re-enable benchmark tracking."))
                            .font(.caption).foregroundStyle(.orange)
                    }
                    HStack {
                        Text(tr("当前市值 (CNY)", "Market Value")).frame(width: 110, alignment: .leading)
                        TextField("24358.68", text: $manualMV)
                    }
                    HStack {
                        Text(tr("估值日期时间", "Valuation Time")).frame(width: 110, alignment: .leading)
                        TextField("YYYY-MM-DD HH:MM:SS", text: $manualDate)
                    }
                }
            } else if tab == "benchmark" {
                VStack(alignment: .leading, spacing: 8) {
                    Text(tr("按跟踪标的涨跌比例实时估算（估值 = 基准市值 × 现价 ÷ 基准价），支持 QQQ 等美股 24×5 夜盘/盘前/盘中/盘后；不改变原人民币成本与币种。",
                            "Tracks proxy move (Est MV = Benchmark MV × Price ÷ Benchmark Price); supports US 24×5 sessions while keeping CNY cost unchanged."))
                        .font(.caption).foregroundStyle(.secondary)
                    HStack {
                        Text(tr("跟踪行情代码", "Track Symbol")).frame(width: 110, alignment: .leading)
                        TextField(tr("如 QQQ / 159632 / 000001", "e.g. QQQ / 159632"), text: $benchSymbol)
                        Button {
                            Task { await lookupBenchmarkSymbol() }
                        } label: {
                            if benchLookingUp { ProgressView().controlSize(.small) }
                            else { Text(tr("识别", "Lookup")) }
                        }
                        .disabled(benchLookingUp || benchSymbol.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    if let info = benchLookupInfo {
                        HStack(spacing: 6) {
                            Text("\(info.symbol) · \(info.currency)")
                            if let p = info.price {
                                Text(tr("现价 ", "Last ") + PortfolioFormat.price(p, decimals: info.decimals))
                            }
                            if let s = info.session, !s.isEmpty {
                                Text("· \(s)")
                            }
                            if let err = info.err, !err.isEmpty {
                                Text(err).foregroundStyle(.orange)
                            }
                        }.font(.caption2).foregroundStyle(.secondary)
                    }
                    HStack {
                        Text(tr("基准市值 (\(position.currency))", "Benchmark MV")).frame(width: 110, alignment: .leading)
                        TextField("25000.00", text: $benchMV)
                    }
                    HStack {
                        Text(tr("同一时点基准价", "Benchmark Price")).frame(width: 110, alignment: .leading)
                        TextField("650.99", text: $benchPrice)
                        if let info = benchLookupInfo, let p = info.price {
                            Button(tr("用现价", "Use Last")) {
                                benchPrice = String(format: "%.*f", info.decimals, p)
                                if let qt = info.quoteTime, !qt.isEmpty {
                                    benchTime = qt
                                }
                            }.controlSize(.small)
                        }
                    }
                    HStack {
                        Text(tr("基准时间", "Benchmark Time")).frame(width: 110, alignment: .leading)
                        TextField("YYYY-MM-DD HH:MM:SS", text: $benchTime)
                        Button(tr("现在", "Now")) { benchTime = nowTimestampText() }.controlSize(.small)
                    }
                    Toggle(tr("我确认期间持仓份额未发生变化（若发生申赎或分红可重新校准基准）",
                              "I confirm shares remained unchanged during this period"), isOn: $benchConfirmed)
                    if position.valuationMode == "benchmark" {
                        Button(tr("清除基准跟踪，退回截图快照", "Clear Benchmark")) {
                            Task { await clearBenchmark() }
                        }.foregroundStyle(.orange)
                    }
                }
            } else if tab == "fx" {
                VStack(alignment: .leading, spacing: 8) {
                    Text(tr("为期初美元持仓补充历史成本汇率 (1 USD = X CNY) 或等价人民币历史总成本。",
                            "Provide historical FX (1 USD = X CNY) or CNY historical total cost."))
                        .font(.caption).foregroundStyle(.secondary)
                    HStack {
                        Text(tr("历史汇率", "Historical FX")).frame(width: 110, alignment: .leading)
                        TextField("7.0000", text: $costFXRate)
                    }
                    HStack {
                        Text(tr("或人民币总成本", "Or Cost (CNY)")).frame(width: 110, alignment: .leading)
                        TextField("7000.00", text: $costCNYInput)
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 8) {
                    Text(tr("补齐实际份额后将按「份额 × 最新有效价」实时估值，默认沿用推算成本，现金与净投入不变。",
                            "Once shares are entered, valuation switches to Shares × Price. Inferred cost is preserved unless overridden."))
                        .font(.caption).foregroundStyle(.secondary)
                    if position.symbol.isEmpty {
                        HStack {
                            Text(tr("关联代码", "Code")).frame(width: 110, alignment: .leading)
                            TextField(tr("基金/股票代码", "Ticker / Code"), text: $linkCode)
                        }
                    }
                    HStack {
                        Text(tr("实际持有份额", "Actual Shares")).frame(width: 110, alignment: .leading)
                        TextField("4000", text: $shares)
                    }
                    Toggle(tr("使用券商实际成本校正推算成本", "Override inferred cost with broker cost"), isOn: $overrideCost)
                    if overrideCost {
                        HStack {
                            Picker("", selection: $costMode) {
                                Text(tr("剩余总成本", "Total Cost")).tag("total")
                                Text(tr("含费均价", "Avg Cost")).tag("avg")
                            }.labelsHidden().frame(width: 110)
                            TextField("8458.80", text: $costValue)
                        }
                    }
                }
            }

            HStack {
                Text(tr("备注", "Note")).frame(width: 110, alignment: .leading)
                TextField(tr("可选", "Optional"), text: $note)
            }

            if !errorMessage.isEmpty {
                Text(errorMessage).font(.callout).foregroundStyle(.red)
            }

            Spacer()
            HStack {
                Spacer()
                Button(tr("取消", "Cancel"), action: onDone).disabled(busy)
                Button(tr("保存", "Save")) { Task { await save() } }
                    .buttonStyle(.borderedProminent).disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 530, height: 470)
    }

    private func lookupBenchmarkSymbol() async {
        benchLookingUp = true
        defer { benchLookingUp = false }
        do {
            let rep = try await feed.portfolioCall("portfolio_lookup", payload: ["market": "", "code": benchSymbol])
            if let info = rep.lookup {
                benchLookupInfo = info
                if !info.symbol.isEmpty { benchSymbol = info.symbol }
                if benchPrice.trimmingCharacters(in: .whitespaces).isEmpty, let p = info.price {
                    benchPrice = String(format: "%.*f", info.decimals, p)
                    if let qt = info.quoteTime, !qt.isEmpty {
                        benchTime = qt
                    }
                }
                errorMessage = ""
            } else {
                errorMessage = rep.error ?? tr("未识别到标的", "Symbol not recognized")
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func clearBenchmark() async {
        busy = true
        defer { busy = false }
        do {
            let rep = try await feed.portfolioCall("portfolio_supplement", payload: [
                "positionId": position.id, "clearBenchmark": true, "note": note
            ])
            if rep.ok { onDone() } else { errorMessage = rep.error ?? "Error" }
        } catch { errorMessage = error.localizedDescription }
    }

    private func save() async {
        busy = true
        errorMessage = ""
        defer { busy = false }
        do {
            if tab == "manual" {
                let rep = try await feed.portfolioCall("portfolio_submit_tx", payload: [
                    "type": "manual_valuation",
                    "account": position.account,
                    "symbol_key": position.symbolKey,
                    "name": position.name,
                    "currency": position.currency,
                    "amount": manualMV,
                    "occurred_at": manualDate,
                    "note": note.isEmpty ? "手工更新估值" : note
                ])
                if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("保存失败", "Failed") }
            } else if tab == "benchmark" {
                let rep = try await feed.portfolioCall("portfolio_supplement", payload: [
                    "positionId": position.id,
                    "setBenchmark": true,
                    "benchmarkSymbol": benchSymbol,
                    "benchmarkMarketValue": benchMV,
                    "benchmarkPrice": benchPrice,
                    "benchmarkTime": benchTime,
                    "benchmarkSharesUnchanged": benchConfirmed,
                    "note": note
                ])
                if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("保存失败", "Failed") }
            } else if tab == "fx" {
                let rep = try await feed.portfolioCall("portfolio_supplement", payload: [
                    "positionId": position.id,
                    "costFxRate": costFXRate,
                    "costCny": costCNYInput,
                    "note": note
                ])
                if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("保存失败", "Failed") }
            } else {
                var payload: [String: Any] = [
                    "positionId": position.id,
                    "shares": shares,
                    "overrideCost": overrideCost,
                    "note": note
                ]
                if !linkCode.trimmingCharacters(in: .whitespaces).isEmpty {
                    payload["code"] = linkCode
                    payload["market"] = linkMarket
                }
                if overrideCost {
                    if costMode == "total" { payload["costOrig"] = costValue }
                    else { payload["avgCostOrig"] = costValue }
                }
                let rep = try await feed.portfolioCall("portfolio_supplement", payload: payload)
                if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("保存失败", "Failed") }
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

// MARK: - 4. Split Manual Summary Sheet

private struct SplitRowDraft: Identifiable {
    let id = UUID()
    var name = ""
    var market = "MANUAL"
    var code = ""
    var shares = ""
    var manualMV = ""
    var cost = ""
}

@MainActor
struct SplitManualSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let position: PositionSnapshot
    let onDone: () -> Void

    @ViewState private var rows: [SplitRowDraft] = [SplitRowDraft(), SplitRowDraft()]
    @ViewState private var errorMessage = ""
    @ViewState private var busy = false

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(tr("拆分明细替换汇总: ", "Split Summary: ") + position.name).font(.headline)
                Spacer()
                Button(tr("关闭", "Close"), action: onDone)
            }
            Text(tr("拆分后将用以下明细替换原汇总持仓，原汇总不会重复计入总资产。",
                    "Detail rows will replace the summary holding so the asset is only counted once."))
                .font(.caption).foregroundStyle(.secondary)

            ScrollView {
                VStack(spacing: 8) {
                    ForEach($rows) { $row in
                        HStack(spacing: 6) {
                            TextField(tr("基金/标的名称", "Name"), text: $row.name)
                            TextField(tr("代码(可选)", "Code(opt)"), text: $row.code).frame(width: 80)
                            TextField(tr("份额(可选)", "Shares(opt)"), text: $row.shares).frame(width: 82)
                            TextField(tr("无份额时填市值", "MV if no shares"), text: $row.manualMV).frame(width: 100)
                            TextField(tr("成本", "Cost"), text: $row.cost).frame(width: 90)
                            Button {
                                if rows.count > 1 { rows.removeAll { $0.id == row.id } }
                            } label: { Image(systemName: "minus.circle") }
                            .buttonStyle(.plain)
                        }
                    }
                    Button {
                        rows.append(SplitRowDraft())
                    } label: {
                        Label(tr("添加一行明细", "Add Detail Row"), systemImage: "plus")
                    }
                }
            }

            if !errorMessage.isEmpty {
                Text(errorMessage).font(.callout).foregroundStyle(.red)
            }

            HStack {
                Spacer()
                Button(tr("取消", "Cancel"), action: onDone).disabled(busy)
                Button(tr("确认拆分替换", "Confirm Split")) { Task { await submit() } }
                    .buttonStyle(.borderedProminent).disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 620, height: 380)
    }

    private func submit() async {
        busy = true
        errorMessage = ""
        defer { busy = false }
        let items: [[String: Any]] = rows.map { r in
            let m = r.code.trimmingCharacters(in: .whitespaces).isEmpty ? "MANUAL" : ""
            return [
                "name": r.name,
                "market": m,
                "code": r.code,
                "shares": r.shares,
                "manualMarketValue": r.manualMV,
                "costOrig": r.cost
            ]
        }
        do {
            let rep = try await feed.portfolioCall("portfolio_split_manual", payload: [
                "positionId": position.id,
                "items": items
            ])
            if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("拆分失败", "Split failed") }
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

// MARK: - 5. Opening Net Invested Sheet

@MainActor
struct NetInvestedSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let initialKnown: Bool
    let initialAmount: String
    let onDone: () -> Void

    @ViewState private var known: Bool
    @ViewState private var amount: String
    @ViewState private var note = ""
    @ViewState private var errorMessage = ""
    @ViewState private var busy = false

    init(feed: Feed, english: Bool, initialKnown: Bool, initialAmount: String, onDone: @escaping () -> Void) {
        self.feed = feed
        self.english = english
        self.initialKnown = initialKnown
        self.initialAmount = initialAmount
        self.onDone = onDone
        _known = ViewState(initialValue: initialKnown)
        _amount = ViewState(initialValue: initialAmount)
    }

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(tr("期初累计净投入", "Opening Net Invested")).font(.headline)
            Toggle(tr("已知期初累计净投入 (CNY)", "Known opening net invested (CNY)"), isOn: $known)
            if known {
                TextField("308070.07", text: $amount)
            } else {
                Text(tr("未知时总投入资产将显示「待补录」", "Displayed as Pending when unknown")).font(.caption).foregroundStyle(.secondary)
            }
            TextField(tr("备注（可选）", "Note (optional)"), text: $note)
            if !errorMessage.isEmpty { Text(errorMessage).font(.callout).foregroundStyle(.red) }
            HStack {
                Spacer()
                Button(tr("取消", "Cancel"), action: onDone).disabled(busy)
                Button(tr("保存", "Save")) {
                    Task {
                        busy = true
                        defer { busy = false }
                        do {
                            let rep = try await feed.portfolioCall("portfolio_set_net_invested", payload: [
                                "known": known, "amount": amount, "note": note
                            ])
                            if rep.ok { onDone() } else { errorMessage = rep.error ?? "Error" }
                        } catch { errorMessage = error.localizedDescription }
                    }
                }.buttonStyle(.borderedProminent).disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 380)
    }
}

// MARK: - 6. Ledger / Transaction History Sheet

@MainActor
struct LedgerSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let upIsRed: Bool
    let onEdit: (TransactionView) -> Void
    let onClose: () -> Void

    @ViewState private var filterAccount = ""
    @ViewState private var errorMessage = ""

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        let txs = (feed.portfolio?.transactions ?? []).filter {
            filterAccount.isEmpty || $0.account == filterAccount
        }
        let accounts = feed.portfolio?.accounts.map(\.account) ?? []
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(tr("资金与交易流水", "Cash & Transaction Ledger")).font(.headline)
                Spacer()
                Picker(tr("账户", "Account"), selection: $filterAccount) {
                    Text(tr("全部账户", "All Accounts")).tag("")
                    ForEach(accounts, id: \.self) { Text($0).tag($0) }
                }.frame(width: 150)
                Button(tr("关闭", "Close"), action: onClose)
            }

            if !errorMessage.isEmpty {
                Text(errorMessage).font(.callout).foregroundStyle(.red)
            }

            if txs.isEmpty {
                Text(tr("暂无流水记录", "No records yet"))
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    LazyVStack(spacing: 6) {
                        ForEach(txs) { tx in
                            HStack(alignment: .top, spacing: 8) {
                                VStack(alignment: .leading, spacing: 2) {
                                    HStack(spacing: 6) {
                                        Text(tx.typeLabel).font(.caption.bold())
                                            .padding(.horizontal, 6).padding(.vertical, 2)
                                            .background(Color.accentColor.opacity(0.14), in: Capsule())
                                        Text(tx.account).font(.callout.weight(.medium))
                                        if let n = tx.name, !n.isEmpty { Text(n).font(.callout) }
                                        if let c = tx.code, !c.isEmpty { Text(c).font(.caption.monospacedDigit()).foregroundStyle(.secondary) }
                                        Text("· \(tx.status)").font(.caption).foregroundStyle(.secondary)
                                    }
                                    HStack(spacing: 10) {
                                        Text(tr("已知时间: ", "Time: ") + (tx.occurredAt.isEmpty ? tr("待补", "Unknown") : tx.occurredAt))
                                        Text(tr("录入: ", "Recorded: ") + tx.recordedAt)
                                        if let q = tx.quantity, let p = tx.price {
                                            Text("\(PortfolioFormat.shares(q)) × \(PortfolioFormat.price(p, decimals: 3)) \(tx.currency)")
                                        }
                                        if let f = tx.fee, f > 0 {
                                            Text(tr("费 ", "Fee ") + PortfolioFormat.amount(f))
                                        }
                                        if let fx = tx.fxRate {
                                            Text(String(format: "FX %.4f", fx))
                                        }
                                    }
                                    .font(.caption2).foregroundStyle(.secondary).monospacedDigit()
                                    if let note = tx.note, !note.isEmpty {
                                        Text(note).font(.caption2).foregroundStyle(.secondary)
                                    }
                                }
                                Spacer()
                                VStack(alignment: .trailing, spacing: 2) {
                                    if let d = tx.cashDeltaOrig {
                                        Text(PortfolioFormat.amount(d, signed: true) + " \(tx.currency)")
                                            .font(.callout.monospacedDigit())
                                            .foregroundStyle(changeTint(d, upIsRed))
                                    }
                                    if let r = tx.realizedPnlCny ?? tx.realizedPnlOrig {
                                        Text(tr("已实现 ", "Realized ") + PortfolioFormat.amount(r, signed: true))
                                            .font(.caption2.monospacedDigit())
                                            .foregroundStyle(changeTint(r, upIsRed))
                                    }
                                    HStack(spacing: 6) {
                                        if tx.editable {
                                            Button(tr("纠错", "Edit")) { onEdit(tx) }.controlSize(.mini)
                                            Button(tr("撤销", "Undo")) {
                                                Task {
                                                    let rep = try? await feed.portfolioCall("portfolio_delete_tx", value: tx.id)
                                                    if rep?.ok == false { errorMessage = rep?.error ?? "" }
                                                }
                                            }.controlSize(.mini).foregroundStyle(.red)
                                        }
                                    }
                                }
                            }
                            .padding(8)
                            .background(Color.secondary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
                        }
                    }
                }
            }
        }
        .padding(16)
        .frame(width: 760, height: 500)
    }
}

// MARK: - 7. Edit / Correct Transaction Sheet

@MainActor
struct EditTransactionSheet: View {
    @ObservedObject var feed: Feed
    let english: Bool
    let upIsRed: Bool
    let tx: TransactionView
    let onDone: () -> Void

    @ViewState private var account: String
    @ViewState private var occurredAt: String
    @ViewState private var quantity: String
    @ViewState private var price: String
    @ViewState private var fee: String
    @ViewState private var amount: String
    @ViewState private var fxRate: String
    @ViewState private var toAmount: String
    @ViewState private var note: String
    @ViewState private var correctionNote = ""
    @ViewState private var preview: MutationPreview?
    @ViewState private var errorMessage = ""
    @ViewState private var busy = false

    init(feed: Feed, english: Bool, upIsRed: Bool, tx: TransactionView, onDone: @escaping () -> Void) {
        self.feed = feed
        self.english = english
        self.upIsRed = upIsRed
        self.tx = tx
        self.onDone = onDone
        _account = ViewState(initialValue: tx.account)
        _occurredAt = ViewState(initialValue: tx.occurredAt)
        _quantity = ViewState(initialValue: tx.quantity.map { PortfolioFormat.shares($0).replacingOccurrences(of: ",", with: "") } ?? "")
        _price = ViewState(initialValue: tx.price.map { String(format: "%.4f", $0) } ?? "")
        _fee = ViewState(initialValue: tx.fee.map { String(format: "%.2f", $0) } ?? "0")
        _amount = ViewState(initialValue: tx.amount.map { String(format: "%.2f", $0) } ?? "")
        _fxRate = ViewState(initialValue: tx.fxRate.map { String(format: "%.4f", $0) } ?? "")
        _toAmount = ViewState(initialValue: tx.toAmount.map { String(format: "%.2f", $0) } ?? "")
        _note = ViewState(initialValue: tx.note ?? "")
    }

    private func tr(_ zh: String, _ en: String) -> String { english ? en : zh }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(tr("交易纠错重算", "Correct & Recalculate Transaction") + " · \(tx.typeLabel)").font(.headline)
                Spacer()
                Button(tr("返回", "Back"), action: onDone)
            }
            Text(tr("保存前将按时间和稳定次序重算全部后续交易，若后续现金或份额不足则拒绝保存。",
                    "All downstream transactions are recalculated in order before saving."))
                .font(.caption).foregroundStyle(.secondary)

            HStack {
                Text(tr("账户", "Account")).frame(width: 90, alignment: .leading)
                TextField("", text: $account)
            }
            HStack {
                Text(tr("发生时间", "Occurred At")).frame(width: 90, alignment: .leading)
                TextField("YYYY-MM-DD HH:MM:SS +08:00", text: $occurredAt)
            }
            if tx.type == "buy" || tx.type == "sell" {
                HStack {
                    Text(tr("数量", "Quantity")).frame(width: 90, alignment: .leading)
                    TextField("", text: $quantity)
                    Text(tr("单价", "Price"))
                    TextField("", text: $price)
                }
                HStack {
                    Text(tr("费用", "Fee")).frame(width: 90, alignment: .leading)
                    TextField("", text: $fee)
                }
            } else {
                HStack {
                    Text(tr("金额", "Amount")).frame(width: 90, alignment: .leading)
                    TextField("", text: $amount)
                }
            }
            if tx.currency == "USD" {
                HStack {
                    Text(tr("汇率", "FX Rate")).frame(width: 90, alignment: .leading)
                    TextField("", text: $fxRate)
                }
            }
            HStack {
                Text(tr("纠错说明", "Reason")).frame(width: 90, alignment: .leading)
                TextField(tr("可选", "Optional"), text: $correctionNote)
            }

            if let p = preview {
                Text(p.valid
                     ? tr("校验通过：现金将变为 ", "Valid: cash becomes ") + PortfolioFormat.amount(p.cashAfter) + " \(p.currency)"
                     : (p.error ?? tr("重算校验失败", "Recalculation failed")))
                .font(.callout)
                .foregroundStyle(p.valid ? .green : .red)
            }
            if !errorMessage.isEmpty {
                Text(errorMessage).font(.callout).foregroundStyle(.red)
            }

            Spacer()
            HStack {
                Button(tr("预览重算", "Preview")) { Task { await runPreview() } }.disabled(busy)
                Spacer()
                Button(tr("取消", "Cancel"), action: onDone).disabled(busy)
                Button(tr("确认保存纠错", "Save Correction")) { Task { await submit() } }
                    .buttonStyle(.borderedProminent).disabled(busy)
            }
        }
        .padding(16)
        .frame(width: 500, height: 390)
    }

    private func payload() -> [String: Any] {
        [
            "id": tx.id,
            "type": tx.type,
            "account": account,
            "occurred_at": occurredAt,
            "market": tx.market ?? "",
            "symbol": tx.symbol ?? "",
            "code": tx.code ?? "",
            "name": tx.name ?? "",
            "currency": tx.currency,
            "quantity": quantity,
            "price": price,
            "fee": fee,
            "amount": amount,
            "fx_rate": fxRate,
            "to_currency": tx.toCurrency ?? "",
            "to_amount": toAmount,
            "note": note,
            "correction_note": correctionNote
        ]
    }

    private func runPreview() async {
        errorMessage = ""
        do {
            let rep = try await feed.portfolioCall("portfolio_preview_edit_tx", payload: payload())
            preview = rep.txPreview
            if rep.txPreview == nil, let err = rep.error { errorMessage = err }
        } catch { errorMessage = error.localizedDescription }
    }

    private func submit() async {
        busy = true
        errorMessage = ""
        defer { busy = false }
        do {
            let rep = try await feed.portfolioCall("portfolio_submit_edit_tx", payload: payload())
            if rep.ok { onDone() } else { errorMessage = rep.error ?? tr("纠错保存失败", "Failed") }
        } catch { errorMessage = error.localizedDescription }
    }
}
