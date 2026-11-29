import Foundation
import SwiftUI

enum SamuelHelper {
    static var url: URL { Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/SamuelData") }
}

struct MarketGroup: Decodable, Identifiable {
    let id: String
    let name: String
    let custom: Bool
}

struct MarketQuote: Decodable, Identifiable {
    let symbol, name, ticker, session, badge, time, price, currency, move: String
    let percent: Double?
    let healthy: Bool
    let source, notice: String
    var id: String { symbol }
}

struct Metric: Decodable {
    let label, value: String
}

struct Milestone: Decodable {
    let title, when, values: String
    let published: Bool
    let time: Int64
    let marker: String
}

struct Article: Decodable {
    let title, byline, tag, url: String
    var link: URL? {
        guard let target = URL(string: url), target.scheme?.lowercased() == "https",
              let host = target.host, !host.isEmpty, target.user == nil, target.password == nil else { return nil }
        return target
    }
}

struct Detail: Decodable {
    let metrics: [Metric]
    let milestones: [Milestone]
    let news: [Article]
    let metricNote, macroStatus, newsStatus, closeDate: String
    let closeChange: Double?
}

struct Intraday: Decodable {
    let symbol: String
    let points: [PricePoint]
    let window: ChartWindow
    let breaks: [Int]
    let base: Double
    let digits: Int
    let loading, sampled: Bool
    let detail: Detail
}

// MARK: - Portfolio Models

struct FXSnapshot: Decodable {
    let pair: String
    let rate: Double?
    let rateText: String?
    let at: String?
    let fetchedAt: String?
    let source: String
    let cached: Bool?
    let err: String?
}

struct SummarySnapshot: Decodable {
    let netInvestedKnown: Bool
    let netInvestedCny: Double?
    let netInvestedText: String
    let netInvestedStatus: String
    let totalAssetsPending: Bool
    let totalAssetsCny: Double?
    let valuedTotalAssetsCny: Double
    let cashTotalCny: Double?
    let valuedCashTotalCny: Double
    let positionsMvPending: Bool
    let positionsMvCny: Double?
    let valuedPositionsMvCny: Double
    let positionsCostPending: Bool
    let positionsCostCny: Double?
    let valuedPositionsCostCny: Double
    let reconcileCostCashCny: Double?
    let unrealizedPending: Bool
    let unrealizedPnlCny: Double?
    let valuedUnrealizedPnlCny: Double
    let unrealizedReturnPct: Double?
    let closedLossPending: Bool?
    let closedLossCny: Double?
    let totalLossPending: Bool?
    let totalLossCny: Double?
    let totalReturnPct: Double?
    let hasSnapshotOrManual: Bool
    let hasBenchmarkEstimate: Bool
    let hasCachedEstimate: Bool
    let hasMissingHistoricalFx: Bool
    let hasInferredSnapshotCost: Bool
}

struct AccountSnapshot: Decodable, Identifiable {
    let account: String
    let cashCny: Double
    let cashUsd: Double
    let cashTotalCny: Double?
    let positionsMvCny: Double?
    let positionsCostCny: Double?
    let unrealizedPnlCny: Double?
    let totalAssetsCny: Double?
    let valuedTotalAssetsCny: Double
    let weightPct: Double?
    let status: String
    var id: String { account }
}

struct PositionSnapshot: Decodable, Identifiable {
    let id: String
    let account: String
    let name: String
    let market: String
    let code: String
    let symbol: String
    let symbolKey: String
    let currency: String
    let sharesKnown: Bool
    let shares: Double?
    let sharesText: String
    let decimals: Int
    let latestPrice: Double?
    let latestPriceText: String
    let quoteChangePct: Double?
    let quoteSession: String?
    let quoteSessionState: String?
    let quoteSource: String?
    let quoteTime: String?
    let quoteReceivedAt: String?
    let quoteStatus: String
    let costOrig: Double?
    let costOrigText: String
    let costCny: Double?
    let costCnyText: String
    let costCnyMissing: Bool
    let costSource: String
    let costSourceLabel: String
    let costFxRate: String?
    let costFxSource: String?
    let costFxTime: String?
    let avgCostOrig: Double?
    let hasPostOpeningBuy: Bool
    let buyCumOrig: Double?
    let buyCumCny: Double?
    let marketValueOrig: Double?
    let marketValueCny: Double?
    let weightPct: Double?
    let unrealizedOrig: Double?
    let unrealizedCny: Double?
    let unrealizedPct: Double?
    let valuationMode: String
    let valuationLabel: String
    let valuedAt: String?
    let importedAt: String?
    let benchmarkSymbol: String?
    let benchmarkMarketValue: String?
    let benchmarkPrice: String?
    let benchmarkTime: String?
    let canSplit: Bool
    let canTrade: Bool
    let missingReason: String?
}

struct CashRowSnapshot: Decodable, Identifiable {
    let id: String
    let account: String
    let name: String
    let currency: String
    let balanceOrig: Double
    let balanceCny: Double?
    let weightPct: Double?
    let status: String
    let missingReason: String?
}

struct TransactionView: Decodable, Identifiable {
    let id: String
    let seq: Int64
    let type: String
    let typeLabel: String
    let account: String
    let occurredAt: String
    let recordedAt: String
    let market: String?
    let symbol: String?
    let code: String?
    let name: String?
    let currency: String
    let quantity: Double?
    let price: Double?
    let fee: Double?
    let amount: Double?
    let fxRate: Double?
    let fxSource: String?
    let fxTime: String?
    let toCurrency: String?
    let toAmount: Double?
    let cashDeltaOrig: Double?
    let cashDeltaCny: Double?
    let realizedPnlOrig: Double?
    let realizedPnlCny: Double?
    let status: String
    let note: String?
    let editable: Bool
    let correctedAt: String?
}

struct PortfolioSnapshot: Decodable {
    let snapshotId: String
    let revision: Int64
    let valuedAt: String
    let baseCurrency: String
    let isEmpty: Bool
    let loadError: String?
    let quoteError: String?
    let fx: FXSnapshot?
    let summary: SummarySnapshot
    let accounts: [AccountSnapshot]
    let positions: [PositionSnapshot]
    let cashRows: [CashRowSnapshot]
    let transactions: [TransactionView]?
    let missingReasons: [String]?
    let valuationTags: [String]?
}

struct MutationPreview: Decodable {
    let valid: Bool
    let error: String?
    let account: String
    let currency: String
    let symbol: String?
    let name: String?
    let cashBefore: Double
    let cashAfter: Double
    let cashDelta: Double
    let toCurrency: String?
    let toCashBefore: Double?
    let toCashAfter: Double?
    let toCashDelta: Double?
    let sharesBefore: Double?
    let sharesAfter: Double?
    let sharesDelta: Double?
    let costBefore: Double?
    let costAfter: Double?
    let realizedPnlOrig: Double?
    let realizedPnlCny: Double?
}

struct ImportDiffRow: Decodable, Identifiable {
    let account: String
    let rowType: String
    let name: String
    let code: String
    let symbol: String
    let currency: String
    let status: String
    let current: String?
    let incoming: String
    var id: String { "\(account)-\(rowType)-\(symbol.isEmpty ? name : symbol)-\(currency)" }
}

struct ImportPreview: Decodable {
    let valid: Bool
    let error: String?
    let batchId: String
    let sameBatchAlready: Bool
    let hasExistingHistory: Bool
    let netInvestedKnown: Bool
    let netInvestedText: String
    let positionsMv: Double
    let cashTotal: Double
    let totalAssets: Double
    let unrealizedPnl: Double
    let inferredCostTotal: Double
    let reconcileCostCash: Double
    let diffs: [ImportDiffRow]?
}

struct LookupResult: Decodable {
    let symbol: String
    let code: String
    let market: String
    let name: String
    let currency: String
    let price: Double?
    let decimals: Int
    let session: String?
    let quoteTime: String?
    let fxRate: Double?
    let fxSource: String?
    let fxAt: String?
    let err: String?
}

struct PortfolioReply: Decodable {
    let reqId: String
    let action: String
    let ok: Bool
    let error: String?
    let snapshot: PortfolioSnapshot?
    let txView: TransactionView?
    let txPreview: MutationPreview?
    let importPreview: ImportPreview?
    let lookup: LookupResult?
    let exportPath: String?
    let backupPath: String?
}

struct PortfolioReplyEnvelope: Decodable {
    let portfolioReply: PortfolioReply
}

struct Frame: Decodable {
    let language: String
    let interval: Int
    let upIsRed, showNet: Bool
    let status, country, latency, up, down, group: String
    let groups: [MarketGroup]
    let quotes: [MarketQuote]
    let chart: Intraday?
    let portfolio: PortfolioSnapshot?
    let notice: String
    let validating: Bool

    func tr(_ chinese: String, _ english: String) -> String {
        language == "en" ? english : chinese
    }
}

func percentText(_ value: Double?) -> String {
    guard let value = value, value.isFinite else { return "–" }
    return String(format: "%+.2f%%", abs(value) < 0.005 ? 0 : value)
}

@MainActor
final class Feed: ObservableObject {
    @Published private(set) var frame: Frame?
    @Published private(set) var portfolio: PortfolioSnapshot?
    @Published private(set) var selected: String?
    @Published private(set) var failed = false
    var onFrame: ((Frame) -> Void)?

    private var process: Process?
    private var output: FileHandle?
    private var input: FileHandle?
    private var buffer = Data()
    private var generation = UUID()
    private var isVisible = false
    private let writer = DispatchQueue(label: "Samuel.command")
    private var pendingReplies: [String: CheckedContinuation<PortfolioReply, Error>] = [:]

    func start() {
        guard process == nil else { return }
        failed = false
        buffer = Data()
        generation = UUID()
        let id = generation
        let helper = SamuelHelper.url
        guard FileManager.default.isExecutableFile(atPath: helper.path) else {
            failed = true
            return
        }
        let child = Process()
        let incoming = Pipe()
        let outgoing = Pipe()
        child.executableURL = helper
        child.standardInput = incoming
        child.standardOutput = outgoing
        child.standardError = FileHandle.nullDevice
        child.terminationHandler = { [weak self] _ in
            DispatchQueue.main.async { self?.exited(id) }
        }
        let read = outgoing.fileHandleForReading
        read.readabilityHandler = { [weak self] handle in
            let data = handle.availableData
            if data.isEmpty { handle.readabilityHandler = nil }
            DispatchQueue.main.async { self?.receive(data, id) }
        }
        do {
            try child.run()
            process = child
            input = incoming.fileHandleForWriting
            output = read
        } catch {
            read.readabilityHandler = nil
            failed = true
        }
    }

    private func receive(_ bytes: Data, _ id: UUID) {
        guard id == generation, !bytes.isEmpty else { return }
        buffer.append(bytes)
        while let end = buffer.firstIndex(of: 10) {
            let line = Data(buffer[..<end])
            buffer.removeSubrange(...end)
            if let envelope = try? JSONDecoder().decode(PortfolioReplyEnvelope.self, from: line) {
                let reply = envelope.portfolioReply
                if let snap = reply.snapshot {
                    portfolio = snap
                }
                if let cont = pendingReplies.removeValue(forKey: reply.reqId) {
                    cont.resume(returning: reply)
                }
                continue
            }
            guard let latest = try? JSONDecoder().decode(Frame.self, from: line) else { continue }
            let changedGroup = frame?.group != latest.group
            frame = latest
            if let snap = latest.portfolio {
                portfolio = snap
            }
            if changedGroup || !latest.quotes.contains(where: { $0.id == selected }) {
                selected = nil
            }
            if isVisible && selected == nil, let quote = latest.quotes.first {
                select(quote.id)
            }
            onFrame?(latest)
        }
        if buffer.count > 8_388_608 { buffer = Data() }
    }

    private func exited(_ id: UUID) {
        guard id == generation else { return }
        stop()
        selected = nil
        failed = true
    }

    func stop() {
        generation = UUID()
        let pending = pendingReplies
        pendingReplies.removeAll()
        for (_, cont) in pending {
            cont.resume(throwing: NSError(domain: "SamuelFeed", code: -1, userInfo: [NSLocalizedDescriptionKey: "行情服务已停止 / Helper stopped"]))
        }
        output?.readabilityHandler = nil
        output = nil
        if let handle = input { writer.async { try? handle.close() } }
        input = nil
        // Closing stdin lets the helper exit; termination also covers a
        // blocked writer or unexpected helper failure.
        if let child = process, child.isRunning { child.terminate() }
        process = nil
    }

    func send(_ action: String, value: String = "", second: String = "", number: Int = 0, on: Bool = false) {
        guard let handle = input,
              var bytes = try? JSONSerialization.data(withJSONObject: [
                "action": action, "value": value, "second": second, "number": number, "on": on
              ]) else { return }
        bytes.append(10)
        let command = bytes
        writer.async { try? handle.write(contentsOf: command) }
    }

    func portfolioCall(_ action: String, value: String = "", second: String = "", on: Bool = false, payload: Any? = nil) async throws -> PortfolioReply {
        guard let handle = input else {
            throw NSError(domain: "SamuelFeed", code: -2, userInfo: [NSLocalizedDescriptionKey: "行情服务未连接 / Data service not connected"])
        }
        let reqId = UUID().uuidString
        var body: [String: Any] = [
            "action": action,
            "value": value,
            "second": second,
            "on": on,
            "reqId": reqId
        ]
        if let payload {
            body["payload"] = payload
        }
        var bytes = try JSONSerialization.data(withJSONObject: body)
        bytes.append(10)
        let command = bytes
        return try await withCheckedThrowingContinuation { cont in
            pendingReplies[reqId] = cont
            writer.async { [weak self] in
                do {
                    try handle.write(contentsOf: command)
                } catch {
                    Task { @MainActor [weak self] in
                        if let pending = self?.pendingReplies.removeValue(forKey: reqId) {
                            pending.resume(throwing: error)
                        }
                    }
                }
            }
            Task { @MainActor [weak self] in
                try? await Task.sleep(nanoseconds: 25_000_000_000)
                if let pending = self?.pendingReplies.removeValue(forKey: reqId) {
                    pending.resume(throwing: NSError(domain: "SamuelFeed", code: -3, userInfo: [NSLocalizedDescriptionKey: "请求超时 / Request timed out"]))
                }
            }
        }
    }

    func setPortfolioVisible(_ visible: Bool) {
        send("portfolio_visible", on: visible)
    }

    func select(_ symbol: String) {
        selected = symbol
        send("open", value: symbol)
    }

    func setVisible(_ visible: Bool) {
        isVisible = visible
        if visible {
            if let symbol = selected ?? frame?.quotes.first?.id { select(symbol) }
        } else {
            send("close")
        }
    }
}
