using System.Net;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.SignalR.Client;

namespace Jobranger.Relay.Tests.Security;

public sealed class NonceLimitTests(RelayFactory factory) : IClassFixture<RelayFactory> {
    private const string nonceRoute = "/pair/nonce";
    private const int requestsPerChannel = 30;
    private const int secondOctet = 65;

    [Theory]
    [InlineData(true)]
    [InlineData(false)]
    public async Task ShouldLetCliReconnectWhenOtherAddressNamesItsChannel(bool paired) {
        using CliKey key = new();
        if (paired) {
            using RelayApi owner = RelayApi.For(factory, Addresses.NextIpv4(secondOctet));
            await owner.Paired(key);
        }

        using RelayApi other = RelayApi.For(factory, Addresses.NextIpv4(secondOctet));
        for (int request = 0; request <= requestsPerChannel; request++) {
            using HttpResponseMessage response = await other.Post(nonceRoute, RelayApi.NonceBody(key.Channel.Value));
        }

        (HttpStatusCode, HttpStatusCode, HubConnectionState) reconnect = await Reconnect(key, Addresses.NextIpv4(secondOctet));

        Assert.Equal((HttpStatusCode.OK, HttpStatusCode.OK, HubConnectionState.Connected), reconnect);
    }

    private async Task<(HttpStatusCode Nonce, HttpStatusCode Session, HubConnectionState Hub)> Reconnect(CliKey key, string address) {
        using RelayApi api = RelayApi.For(factory, address);
        using HttpResponseMessage nonce = await api.Post(nonceRoute, RelayApi.NonceBody(key.Channel.Value));
        if (nonce.StatusCode != HttpStatusCode.OK) {
            return (nonce.StatusCode, default, HubConnectionState.Disconnected);
        }

        using HttpResponseMessage session = await api.Post("/session/cli", key.Proof(CliKey.SessionCli, (string)(await RelayApi.Json(nonce))["nonce"]!));
        if (session.StatusCode != HttpStatusCode.OK) {
            return (nonce.StatusCode, session.StatusCode, HubConnectionState.Disconnected);
        }

        await using HubPeer cli = await RelayClients.ConnectAsync(factory, (string)(await RelayApi.Json(session))["handle"]!, null, address);
        return (nonce.StatusCode, session.StatusCode, cli.Connection.State);
    }
}
