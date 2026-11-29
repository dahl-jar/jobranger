using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Link;

public sealed class HubConnectorTests : IAsyncLifetime {
    private const string refusedHandle = "refused-handle-7f3c9a";

    private readonly RelayProcess relay = new();
    private HubConnector connector = null!;

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    public async ValueTask InitializeAsync() {
        await relay.StartAsync();
        connector = new HubConnector(relay.Address, TimeProvider.System);
    }

    public async ValueTask DisposeAsync() => await relay.DisposeAsync();

    [Fact]
    public async Task ShouldKeepHandleOutOfError_WhenRelayRejectsHandle() {
        RelayUnavailableException refused =
            await Assert.ThrowsAsync<RelayUnavailableException>(() => connector.ConnectAsync(refusedHandle, Token));

        Assert.DoesNotContain(refusedHandle, refused.ToString(), StringComparison.Ordinal);
    }
}
