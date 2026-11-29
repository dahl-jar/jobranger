using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Link;

public sealed class HubConnectionFailureTests {
    private const string handle = "cli-handle";

    private static readonly TimeSpan connectTimeout = TimeSpan.FromSeconds(15);

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    [Fact]
    public async Task ShouldReportUnavailable_WhenHubNeverAnswersUpgrade() {
        await using FakeHub hub = FakeHub.Start();
        RecordingTime time = new();
        Task<IRelayConnection> connecting = new HubConnector(hub.Address, time).ConnectAsync(handle, Token);
        await time.WaitForAsync(connectTimeout);

        time.Advance(connectTimeout);

        await Assert.ThrowsAsync<RelayUnavailableException>(() => connecting.WaitAsync(TestWaits.Step, Token));
    }
}
