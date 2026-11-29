using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Logging;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Logging;

[UnsupportedOSPlatform("windows")]
public sealed class LogFilesTests : IDisposable {
    private const int keepDays = 14;

    private static readonly DateOnly today = new(2026, 9, 16);

    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldDeleteJsonlFile_WhenOlderThan14Days() {
        string[] names = [
            "2026-08-31.jsonl", "2026-09-01.jsonl", "2026-09-02.jsonl", "2026-02-30.jsonl", "2026-08-01.log", "notes.txt",
        ];
        foreach (string name in names) {
            File.WriteAllText(temp.File(name), "x");
        }

        int removed = LogFiles.Prune(temp.Path, today, keepDays);

        Assert.Equal(
            "2 2026-02-30.jsonl,2026-08-01.log,2026-09-02.jsonl,notes.txt",
            $"{removed} {string.Join(',', Directory.GetFiles(temp.Path).Select(Path.GetFileName).Order(StringComparer.Ordinal))}");
    }

    [Fact]
    public void ShouldEscapeControlCharacters_WhenFormattingLine() {
        JsonObject entry = new() {
            ["ts"] = "2026-09-16T08:00:00+02:00",
            ["level"] = "info",
            ["event"] = "source.done",
            ["source"] = "\u001b[2J\u0007\r\n\terror forged\u202e\u2028\U000E0001",
        };

        string line = LogFiles.FormatLine(entry);

        Assert.Equal(
            "2026-09-16T08:00:00+02:00 info source.done source=\\x1b[2J\\x07\\r\\n\\terror forged\\u202e\\u2028\\U000e0001",
            line);
    }
}
