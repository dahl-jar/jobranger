using Jobranger.Messaging.Channels;
using Jobranger.Relay.Core.Channels;
using Jobranger.Relay.Core.Tests.Mocks;
using Jobranger.Relay.Core.Tokens;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Channels;

public sealed class ChannelRegistryTests : IDisposable {
    private const string cli = "cli-one";
    private const string otherCli = "cli-two";
    private const string browser = "web-one";
    private const string otherBrowser = "web-two";
    private const string sid = "sid-one";
    private const int sidsPerConnection = 32;
    private const int channelBytesBurst = 524_288;

    private readonly ChannelRegistry registry = new(new FakeTimeProvider());

    [Fact]
    public void ShouldRefuseSidFromConnectionOutsideChannel() {
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, cli, null);

        SidOutcome bound = registry.BindSid(ChannelIds.One, browser, sid);

        Assert.Equal(SidOutcome.Taken, bound);
    }

    [Fact]
    public void ShouldForgetChannelAfterLastSocketLeaves() {
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, cli, null);
        Assert.True(registry.TryConsumeBytes(ChannelIds.One, RelayRole.Cli, channelBytesBurst));
        registry.Leave(ChannelIds.One, RelayRole.Cli, cli);
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, otherCli, null);

        bool consumed = registry.TryConsumeBytes(ChannelIds.One, RelayRole.Cli, channelBytesBurst);

        Assert.True(consumed);
    }

    [Fact]
    public void ShouldKeepCliOnlineWhenReplacedConnectionLeaves() {
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, cli, null);
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, otherCli, null);
        registry.Leave(ChannelIds.One, RelayRole.Cli, cli);

        Presence presence = registry.Snapshot(ChannelIds.One);

        Assert.Equal(new Presence(true, 0), presence);
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public void ShouldFreeBrowserSidsWhenCliIsReplaced(bool replaced) {
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, cli, null);
        FillSids();
        if (replaced) {
            registry.TryJoin(ChannelIds.One, RelayRole.Cli, otherCli, null);
        } else {
            registry.Leave(ChannelIds.One, RelayRole.Cli, cli);
        }

        SidOutcome bound = registry.BindSid(ChannelIds.One, browser, "sid-extra");

        Assert.Equal(SidOutcome.Bound, bound);
    }

    public void Dispose() => registry.Dispose();

    [Fact]
    public void ShouldRefuseBrowserJoinWithoutGrant() {
        registry.TryJoin(ChannelIds.One, RelayRole.Cli, cli, null);

        JoinResult joined = registry.TryJoin(ChannelIds.One, RelayRole.Web, browser, null);

        Assert.Equal(JoinOutcome.TicketFull, joined.Outcome);
    }

    private static string GrantOf(string connectionId) => $"grant-{connectionId}";

    private void FillSids() {
        JoinBrowsers();
        for (int index = 0; index < sidsPerConnection; index++) {
            Assert.Equal(SidOutcome.Bound, registry.BindSid(ChannelIds.One, browser, $"sid-{index}"));
        }
    }

    private void JoinBrowsers() {
        registry.TryJoin(ChannelIds.One, RelayRole.Web, browser, GrantOf(browser));
        registry.TryJoin(ChannelIds.One, RelayRole.Web, otherBrowser, GrantOf(otherBrowser));
    }
}
