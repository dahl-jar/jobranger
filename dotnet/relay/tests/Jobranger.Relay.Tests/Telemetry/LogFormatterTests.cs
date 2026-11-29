using System.Text.Json.Nodes;
using Jobranger.Relay.Telemetry;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Relay.Tests.Telemetry;

public sealed class LogFormatterTests {
    [Fact]
    public void ShouldRedactAccessTokenFromLine() {
        const string url = "http://relay.test/hub?access_token=handle-one&id=1";
        List<KeyValuePair<string, object?>> state = [new("QueryString", url)];
        LogEntry<List<KeyValuePair<string, object?>>> entry = new(
            LogLevel.Information, "Microsoft.AspNetCore.Hosting.Diagnostics", new EventId(1), state, new InvalidOperationException(url), (_, _) => url);

        string output = Written(entry);

        Assert.DoesNotContain("handle-one", output, StringComparison.Ordinal);
        Assert.Equal("http://relay.test/hub?access_token=[redacted]&id=1", (string?)JsonNode.Parse(output)!["Message"]);
    }

    private static string Written<TState>(LogEntry<TState> entry) {
        using StringWriter output = new();
        new RelayJsonFormatter().Write(entry, null, output);
        return output.ToString();
    }
}
