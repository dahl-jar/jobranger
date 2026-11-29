using System.Net;
using Jobranger.Relay.Tests.Mocks;

namespace Jobranger.Relay.Tests.Security;

public sealed class RateLimitTests(RelayFactory factory) : IClassFixture<RelayFactory> {
    private const int claimBurst = 5;

    [Fact]
    public async Task ShouldReturn429AfterClaimBurstFromOneAddress() {
        using RelayApi api = RelayApi.For(factory, Addresses.Next());
        await api.Claims(claimBurst);
        string prefix = Addresses.NextBlock();
        using RelayApi first = RelayApi.For(factory, $"{prefix}:0:0:0:0:1");
        using RelayApi second = RelayApi.For(factory, $"{prefix}:0:aaaa:bbbb:cccc:2");
        await first.Claims(claimBurst);

        using HttpResponseMessage response = await api.Claim("BBBB-BBBB");
        using HttpResponseMessage sharedPrefix = await second.Claim("BBBB-BBBB");

        Assert.Equal((HttpStatusCode.TooManyRequests, "rate_limited"), await RelayApi.Problem(response));
        Assert.True(response.Headers.RetryAfter?.Delta > TimeSpan.Zero);
        Assert.Equal(HttpStatusCode.TooManyRequests, sharedPrefix.StatusCode);
    }
}
