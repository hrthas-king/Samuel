import Foundation

struct SentinelCLITrace {
    private let directory: URL
    let output: URL
    let command: URL

    init(label: String) throws {
        let files = FileManager.default
        directory = files.temporaryDirectory.appendingPathComponent("Samuel-CLI-\(UUID().uuidString)", isDirectory: true)
        output = directory.appendingPathComponent("progress.log")
        command = directory.appendingPathComponent("Samuel CLI.command")
        try files.createDirectory(at: directory, withIntermediateDirectories: false,
                                  attributes: [.posixPermissions: 0o700])
        do {
            let title = label.unicodeScalars.filter { !CharacterSet.controlCharacters.contains($0) }
                .map(String.init).joined()
            try "Samuel · \(title)\n正在读取宏观数据… / Reading macro data…\n"
                .write(to: output, atomically: true, encoding: .utf8)
            try files.setAttributes([.posixPermissions: 0o600], ofItemAtPath: output.path)
            try Self.viewer.write(to: command, atomically: true, encoding: .utf8)
            try files.setAttributes([.posixPermissions: 0o700], ofItemAtPath: command.path)
        } catch {
            discard()
            throw error
        }
    }

    func finish(_ message: String?) {
        if let message, let file = try? FileHandle(forWritingTo: output) {
            if (try? file.seekToEnd()) != nil { try? file.write(contentsOf: Data((message + "\n").utf8)) }
            try? file.close()
        }
        try? Data().write(to: directory.appendingPathComponent("finished"), options: .atomic)
    }

    func discard() {
        try? FileManager.default.removeItem(at: directory)
    }

    private static let viewer = #"""
    #!/bin/sh
    cd "$(/usr/bin/dirname "$0")" || exit 1
    exec 3<progress.log
    if IFS= read -r title <&3; then
        printf '\033]0;%s\007%s\n' "$title" "$title"
    fi
    while :; do
        if IFS= read -r line <&3; then
            printf '%s\n' "$line"
        elif [ -f finished ] || [ ! -f progress.log ]; then
            while IFS= read -r line <&3; do printf '%s\n' "$line"; done
            exit 0
        else
            /bin/sleep 0.2
        fi
    done
    """# + "\n"
}
