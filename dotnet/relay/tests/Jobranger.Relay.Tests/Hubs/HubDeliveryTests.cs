using Jobranger.Relay.Hubs;
using Jobranger.Relay.Security;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Tests.Hubs;

public sealed class HubDeliveryTests {
    private const string method = "Receive";

    private static readonly TimeSpan sendTimeout = TimeSpan.FromSeconds(5);

    private readonly FakeTimeProvider time = new();
    private readonly HubConnections connections = new();
    private readonly FakeHubConnection stalled = new("web-stalled", stalls: true);
    private readonly FakeHubConnection reading = new("web-reading");
    private readonly HubDelivery delivery;

    public HubDeliveryTests() {
        connections.Add(stalled);
        connections.Add(reading);
        delivery = new HubDelivery(connections, time, new RefusalSampler(time), NullLoggerFactory.Instance);
    }

    [Fact]
    public async Task ShouldCloseOnlyConnectionThatStallsPastSendTimeout() {
        Task sending = delivery.Send([stalled.ConnectionId, reading.ConnectionId], method, []);
        int deliveredWhileStalled = reading.Written.Count;
        time.Advance(sendTimeout);

        await sending;

        Assert.Equal((1, true, false), (deliveredWhileStalled, stalled.Aborted, reading.Aborted));
    }

}
