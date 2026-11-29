using System.Runtime.CompilerServices;
using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Logging;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Logging;

[UnsupportedOSPlatform("windows")]
public sealed class JsonLoggerProviderTests : IDisposable {
    private const string category = "Jobranger.Cli.Tests.Logging";
    private const string leakedText = "Senior developer wanted, CV attached";
    private const int maxChars = 64;
    private const string localDayFile = "2026-10-13.jsonl";
    private const string zoneName = "plus-two";

    private static readonly DateTimeOffset utcEvening = new(2026, 10, 12, 23, 30, 0, TimeSpan.Zero);
    private static readonly TimeZoneInfo plusTwo =
        TimeZoneInfo.CreateCustomTimeZone(zoneName, TimeSpan.FromHours(2), zoneName, zoneName);

    private readonly TempDir temp = new();
    private readonly FakeTimeProvider time = AfterLocalMidnight();
    private readonly JsonLoggerProvider provider;

    public JsonLoggerProviderTests() {
        provider = new JsonLoggerProvider(new JsonLogWriter(temp.Path), time);
    }

    public static TheoryData<object?, string> SafeValues => new() {
        { "nav", "\"nav\"" },
        { new string('x', 100), "\"" + new string('x', maxChars) + "\"" },
        { double.NaN, "\"nan\"" },
        { double.PositiveInfinity, "\"inf\"" },
        { double.NegativeInfinity, "\"-inf\"" },
        { 2.5, "2.5" },
        { 3, "3" },
        { 3L, "3" },
        { 1.25m, "1.25" },
        { true, "true" },
        { new Uri("https://example.test"), "null" },
    };

    public void Dispose() {
        provider.Dispose();
        temp.Dispose();
    }

    [Fact]
    public void ShouldDropField_WhenNotInAllowlist() {
        Log("source.done", ("source", "nav"), ("cv_text", leakedText));

        JsonObject entry = Assert.Single(Lines());
        Assert.Equal(
            ("nav", false, false),
            ((string?)entry["source"], entry.ContainsKey("cv_text"),
                File.ReadAllText(temp.File(localDayFile)).Contains(leakedText, StringComparison.Ordinal)));
    }

    [Theory]
    [MemberData(nameof(SafeValues))]
    public void ShouldWriteSafeValue_WhenFieldIsAllowed(object? value, string expected) {
        Log("source.done", ("source", value));

        JsonNode? written = Assert.Single(Lines())["source"];
        Assert.Equal(JsonNode.Parse(expected)?.ToJsonString() ?? "null", written?.ToJsonString() ?? "null");
    }

    [Fact]
    public void ShouldLogTypeWithoutMessage_WhenExceptionIsLogged() {
        LogException(CaughtException());

        string line = File.ReadAllText(temp.File(localDayFile));
        Assert.Equal(
            ("InvalidOperationException", false),
            ((string?)Assert.Single(Lines())["error_type"], line.Contains(leakedText, StringComparison.Ordinal)));
    }

    private static FakeTimeProvider AfterLocalMidnight() {
        FakeTimeProvider clock = new(utcEvening);
        clock.SetLocalTimeZone(plusTwo);
        return clock;
    }

    private static string Render<TState>(TState state, Exception? error) => leakedText;

    private static InvalidOperationException CaughtException() {
        try {
            ThrowWithSecret();
        } catch (InvalidOperationException error) {
            return error;
        }
        throw new InvalidOperationException("ThrowWithSecret returned without throwing");
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    private static void ThrowWithSecret() => throw new InvalidOperationException(leakedText);

    private void LogException(Exception error) => LogAt(LogLevel.Error, "source.failed", error);

    private void Log(string? name, params (string Key, object? Value)[] fields) =>
        LogAt(LogLevel.Information, name, null, fields);

    private void LogAt(LogLevel level, string? name, Exception? error, params (string Key, object? Value)[] fields) {
        IReadOnlyList<KeyValuePair<string, object?>> state = LogLines.Fields(fields);
        provider.CreateLogger(category).Log(level, new EventId(1, name), state, error, Render);
    }

    private IReadOnlyList<JsonObject> Lines() => LogLines.Read(temp.File(localDayFile));
}
