using System.Net;
using System.Text.Json.Nodes;
using Jobranger.Relay.Tests.Mocks;

namespace Jobranger.Relay.Tests.Endpoints;

public sealed class PairingEndpointTests(RelayFactory factory) : IClassFixture<RelayFactory>, IDisposable {
    private readonly RelayApi api = RelayApi.For(factory, Addresses.Next());

    [Fact]
    public async Task ShouldRejectPairStartWithReusedNonce() {
        using CliKey key = new();
        string nonce = await api.Nonce();
        using HttpResponseMessage first = await api.Post("/pair/start", key.Proof(CliKey.PairStart, nonce));

        using HttpResponseMessage second = await api.Post("/pair/start", key.Proof(CliKey.PairStart, nonce));

        Assert.Equal((HttpStatusCode.BadRequest, "invalid_nonce"), await RelayApi.Problem(second));
    }

    [Fact]
    public async Task ShouldRejectPairStartSignedByAnotherKey() {
        using CliKey key = new();
        using CliKey other = new();
        string nonce = await api.Nonce();
        JsonObject proof = key.Proof(CliKey.PairStart, nonce);
        proof["signature"] = other.Sign(CliKey.PairStart, nonce);

        using HttpResponseMessage response = await api.Post("/pair/start", proof);

        Assert.Equal((HttpStatusCode.BadRequest, "invalid_signature"), await RelayApi.Problem(response));
    }

    public void Dispose() => api.Dispose();
}
