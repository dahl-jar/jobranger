using Jobranger.Messaging.Channels;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.SignalR.Client;

namespace Jobranger.Relay.Tests.Hubs;

public sealed class HubTests(RelayFactory factory) : IClassFixture<RelayFactory> {
    private static readonly TimeSpan silence = TimeSpan.FromHours(1);
    private static readonly TimeSpan clientTimeout = TimeSpan.FromSeconds(30);
    private static readonly TimeSpan beforeTimeout = TimeSpan.FromSeconds(20);

    [Fact]
    public async Task ShouldRejectEnvelopeForAnotherChannel() {
        await using HubPeer browser = await RelayClients.ConnectWebAsync(factory, RelayClients.NewChannel());

        string reason = await browser.Rejection(Envelopes.Data(RelayClients.NewChannel(), Envelopes.NewSid()).ToJsonString());

        Assert.Equal("channel_mismatch", reason);
    }

    [Fact]
    public async Task ShouldTellReplacedCliBeforeClosingIt() {
        ChannelId channel = RelayClients.NewChannel();
        await using HubPeer first = await RelayClients.ConnectCliAsync(factory, channel);
        await using HubPeer second = await RelayClients.ConnectCliAsync(factory, channel);

        await first.WasReplaced();

        Assert.Equal(string.Empty, await first.Closed);
    }

    [Fact]
    public async Task ShouldCloseSilentBrowserAndEndItsSessions() {
        ChannelId channel = RelayClients.NewChannel();
        await using HubPeer cli = await RelayClients.ConnectCliAsync(factory, channel);
        await using HubPeer browser = await RelayClients.ConnectWebAsync(factory, channel, silence);
        string sid = Envelopes.NewSid();
        await browser.Send(Envelopes.Hello(channel, sid).ToJsonString());
        await cli.Next(HubPeer.Receive);
        factory.Time.Advance(beforeTimeout);
        await cli.Send(Envelopes.Data(channel, sid).ToJsonString());
        factory.Time.Advance(clientTimeout - beforeTimeout);

        string notice = await cli.Next(HubPeer.SessionsClosed);

        Assert.Equal(($$"""{"sids":["{{sid}}"]}""", HubConnectionState.Connected), (notice, cli.Connection.State));
    }
}
