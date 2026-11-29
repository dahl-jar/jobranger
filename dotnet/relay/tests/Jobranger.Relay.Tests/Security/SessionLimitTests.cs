using System.Net;
using System.Text.Json.Nodes;
using Jobranger.Relay.Security;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection;

namespace Jobranger.Relay.Tests.Security;

public sealed class SessionLimitTests(RelayFactory factory) : IClassFixture<RelayFactory> {
    private const string cliRoute = "/session/cli";
    private const int failedSessionsPerAddress = 120;
    private const int floodClients = 300;
    private const int addressesPerNetwork = 250;
    private const int secondOctet = 64;

    [Fact]
    public async Task ShouldIssueHandlesToPairedChannelDuringAddressFlood() {
        using WebApplicationFactory<Program> capped = factory.WithWebHostBuilder(builder => builder.ConfigureTestServices(services =>
            services.AddSingleton(new RelayRateLimiter(factory.Time, maxPartitions: 1, overflowShards: 1))));
        using CliKey key = new();
        using RelayApi owner = RelayApi.For(capped, "192.0.2.10");
        JsonObject paired = await owner.Paired(key);
        string ticket = (string)paired["ticket"]!;
        string channel = (string)paired["channel"]!;
        for (int client = 1; client <= floodClients; client++) {
            using RelayApi flood = RelayApi.For(capped, $"198.18.{client / addressesPerNetwork}.{(client % addressesPerNetwork) + 1}");
            using HttpResponseMessage refused = await flood.WebSession("not-a-ticket");
            using HttpResponseMessage nonceFlood = await flood.Post("/pair/nonce", RelayApi.NonceBody(null));
        }

        using RelayApi reconnecting = RelayApi.For(capped, "198.18.0.251");
        using HttpResponseMessage nonce = await reconnecting.Post("/pair/nonce", RelayApi.NonceBody(channel));
        string issued = (string)(await RelayApi.Json(nonce))["nonce"]!;
        using HttpResponseMessage cli = await reconnecting.Post(cliRoute, key.Proof(CliKey.SessionCli, issued));
        using HttpResponseMessage web = await reconnecting.WebSession(ticket);

        Assert.Equal((HttpStatusCode.OK, HttpStatusCode.OK, HttpStatusCode.OK), (nonce.StatusCode, cli.StatusCode, web.StatusCode));
    }

    [Fact]
    public async Task ShouldRefuseFailedSessionsPastAddressLimit() {
        using RelayApi api = RelayApi.For(factory, Addresses.NextIpv4(secondOctet));
        for (int attempt = 1; attempt < failedSessionsPerAddress; attempt++) {
            using HttpResponseMessage failed = await api.WebSession("not-a-ticket");
        }

        using HttpResponseMessage last = await api.WebSession("not-a-ticket");
        using HttpResponseMessage refused = await api.WebSession("not-a-ticket");

        Assert.Equal((HttpStatusCode.BadRequest, HttpStatusCode.TooManyRequests), (last.StatusCode, refused.StatusCode));
    }
}
