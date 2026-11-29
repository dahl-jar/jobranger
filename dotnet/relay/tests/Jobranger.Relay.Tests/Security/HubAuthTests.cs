using System.Net;
using Jobranger.Messaging.Channels;
using Jobranger.Relay.Core.Tokens;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.SignalR.Client;

namespace Jobranger.Relay.Tests.Security;

public sealed class HubAuthTests(RelayFactory factory) : IClassFixture<RelayFactory> {
    private const string foreignOrigin = "https://other.test";
    private const string issuedWebHandle = "issued-web-handle";
    private const string issuedCliHandle = "issued-cli-handle";
    private const int socketsPerAddress = 10;
    private const int failedAttemptsPerWindow = 120;
    private const int requestsBeyondBlockShare = 60;
    private const int smallHubSocketCap = 2;
    private const int socketsPerNetwork = 16;

    [Fact]
    public async Task ShouldReturn429AfterRepeatedHubAuthFailures() {
        string address = Addresses.Next();
        await FailAuth(address, failedAttemptsPerWindow);

        string refusal = await BadHandleRefusal(address);

        Assert.Contains("429", refusal, StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldReleaseHubSocketPermitsOfClosedRequests() {
        string block = Addresses.NextBlock();
        for (int network = 0; network < requestsBeyondBlockShare - 1; network++) {
            Assert.Contains("401", await BadHandleRefusal($"{block}:{network:x}::1"), StringComparison.Ordinal);
        }

        string refusal = await BadHandleRefusal($"{block}:ffff::1");

        Assert.Contains("401", refusal, StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldChargeTicketFullJoinToAddress() {
        string address = Addresses.Next();
        ChannelId channel = RelayClients.NewChannel();
        string handle = RelayClients.Handle(factory, channel, RelayRole.Web);
        await using HubPeer first = await RelayClients.ConnectAsync(factory, handle, RelayFactory.SiteOrigin);
        await using HubPeer second = await RelayClients.ConnectAsync(factory, handle, RelayFactory.SiteOrigin);
        await FailAuth(address, failedAttemptsPerWindow - 1);
        await using (HubPeer third = RelayClients.Build(factory, handle, RelayFactory.SiteOrigin, address)) {
            await third.Connection.StartAsync(TestContext.Current.CancellationToken);
            Assert.Equal("ticket_full", await third.Closed);
        }

        string refusal = await BadHandleRefusal(address);

        Assert.Contains("429", refusal, StringComparison.Ordinal);
    }

    [Theory]
    [InlineData(null, null, "missing_handle")]
    [InlineData("not-a-handle", null, "invalid_handle")]
    [InlineData(issuedWebHandle, null, "wrong_origin")]
    [InlineData(issuedCliHandle, foreignOrigin, "wrong_origin")]
    public async Task ShouldNameRefusalInUnauthorizedProblem(string? token, string? origin, string code) {
        string? handle = token switch {
            issuedWebHandle => RelayClients.Handle(factory, RelayClients.NewChannel(), RelayRole.Web),
            issuedCliHandle => RelayClients.Handle(factory, RelayClients.NewChannel(), RelayRole.Cli),
            _ => token,
        };
        using RelayApi api = RelayApi.For(factory, Addresses.Next());
        using HttpRequestMessage upgrade = HubUpgrade(handle, origin);

        using HttpResponseMessage response = await api.Send(upgrade);

        Assert.Equal((HttpStatusCode.Unauthorized, code), await RelayApi.Problem(response));
    }

    [Fact]
    public async Task ShouldAdmitHubSocketAfterOneCloses() {
        await using RelayFactory small = SmallRelay();
        await using HubPeer first = await RelayClients.ConnectCliAsync(small, RelayClients.NewChannel());
        string closed = Addresses.Next();
        HubPeer second = await RelayClients.ConnectCliAsync(small, RelayClients.NewChannel(), closed);
        string address = Addresses.Next();
        await second.DisposeAsync();
        await WaitForGateSlot(small, closed);

        await using HubPeer third = await RelayClients.ConnectCliAsync(small, RelayClients.NewChannel(), address);
        await using RelayFactory own = new();
        string block = Addresses.NextBlock();
        List<HubPeer> open = await FillNetwork(own, block);
        string networkAddress = $"{block}:ff::1";
        await open[0].DisposeAsync();
        await WaitForGateSlot(own, networkAddress);
        await using HubPeer later = await RelayClients.ConnectCliAsync(own, RelayClients.NewChannel(), networkAddress);

        Assert.Equal((HubConnectionState.Connected, HubConnectionState.Connected), (third.Connection.State, later.Connection.State));
        foreach (HubPeer peer in open.Skip(1)) {
            await peer.DisposeAsync();
        }
    }

    private static RelayFactory SmallRelay() {
        RelayFactory small = new();
        small.HubSocketCap = smallHubSocketCap;
        return small;
    }

    private static Task WaitForGateSlot(RelayFactory relay, string networkAddress) =>
        relay.HubRequestEnds.Ended(networkAddress);

    private static async Task<List<HubPeer>> FillNetwork(RelayFactory relay, string block) {
        List<HubPeer> open = [];
        for (int socket = 0; socket < socketsPerNetwork; socket++) {
            string address = $"{block}:{socket / socketsPerAddress:x}::1";
            open.Add(await RelayClients.ConnectCliAsync(relay, RelayClients.NewChannel(), address));
        }

        return open;
    }

    private static HttpRequestMessage HubUpgrade(string? handle, string? origin = null) {
        string query = handle is null ? string.Empty : $"?access_token={Uri.EscapeDataString(handle)}";
        HttpRequestMessage upgrade = new(HttpMethod.Get, $"/hub{query}");
        upgrade.Headers.Connection.Add("Upgrade");
        upgrade.Headers.Upgrade.Add(new System.Net.Http.Headers.ProductHeaderValue("websocket"));
        upgrade.Headers.Add("Sec-WebSocket-Version", "13");
        upgrade.Headers.Add("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==");
        if (origin is not null) {
            upgrade.Headers.Add("Origin", origin);
        }

        return upgrade;
    }

    private async Task FailAuth(string address, int attempts) {
        for (int attempt = 0; attempt < attempts; attempt++) {
            Assert.Contains("401", await BadHandleRefusal(address), StringComparison.Ordinal);
        }
    }

    private async Task<string> BadHandleRefusal(string address) {
        await using HubPeer peer = RelayClients.Build(factory, "not-a-handle", null, address);
        return await Refusal(peer);
    }

    private static async Task<string> Refusal(HubPeer peer) {
        Exception error = await Assert.ThrowsAnyAsync<Exception>(
            () => peer.Connection.StartAsync(TestContext.Current.CancellationToken));
        return error.Message;
    }
}
