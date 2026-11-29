using Jobranger.Relay.Hubs;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.SignalR;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Testing;

namespace Jobranger.Relay.Tests.Hubs;

public sealed class HubErrorFilterTests : IDisposable {
    private readonly FakeLoggerProvider provider = new();
    private readonly LoggerFactory loggers;
    private readonly HubErrorFilter filter;

    public HubErrorFilterTests() {
        loggers = new LoggerFactory([provider]);
        filter = new HubErrorFilter(loggers);
    }

    public static IEnumerable<TheoryDataRow<Func<IHubFilter, Task>>> Failures() =>
    [
        new(filter => filter.InvokeMethodAsync(Invocation(), _ => throw new InvalidOperationException("broken hub")).AsTask()) { TestDisplayName = "invocation" },
        new(filter => filter.OnConnectedAsync(Lifetime(), _ => throw new InvalidOperationException("broken join"))) { TestDisplayName = "connecting" },
        new(filter => filter.OnDisconnectedAsync(Lifetime(), null, (_, _) => throw new InvalidOperationException("broken leave"))) { TestDisplayName = "disconnecting" },
    ];

    [Theory]
    [MemberData(nameof(Failures))]
    public async Task ShouldLogUnexpectedHubFailure(Func<IHubFilter, Task> fail) {
        await Assert.ThrowsAsync<InvalidOperationException>(() => fail(filter));

        FakeLogRecord record = Assert.Single(provider.Collector.GetSnapshot());

        Assert.Equal(LogLevel.Error, record.Level);
    }

    public void Dispose() {
        loggers.Dispose();
        provider.Dispose();
    }

    private static HubInvocationContext Invocation() => new(
        new FakeCaller("cli-one"), new ServiceCollection().BuildServiceProvider(), new ProbeHub(), typeof(ProbeHub).GetMethod(nameof(ProbeHub.Send))!, []);

    private static HubLifetimeContext Lifetime() => new(new FakeCaller("cli-one"), new ServiceCollection().BuildServiceProvider(), new ProbeHub());

    private sealed class ProbeHub : Hub {
        public static void Send() {
        }
    }
}
