using System.Net;
using Jobranger.Relay.Core.Sweeping;
using Jobranger.Relay.Tests.Mocks;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection;

namespace Jobranger.Relay.Tests.Health;

public sealed class HealthTests {
    private const string livePath = "/healthz";
    private const string readyPath = "/readyz";

    [Fact]
    public async Task ShouldFailLivenessWhenSweeperStalledPastDeadline() {
        using RelayFactory factory = new();
        using StalledStore stalled = new();
        using HttpClient client = (await Stall(factory, stalled, SweeperTiming.DeadAfter)).CreateClient();

        HttpStatusCode[] statuses = [await Status(client, livePath), await Status(client, readyPath)];

        Assert.Equal([HttpStatusCode.ServiceUnavailable, HttpStatusCode.ServiceUnavailable], statuses);
    }

    private static async Task<WebApplicationFactory<Program>> Stall(RelayFactory factory, StalledStore stalled, TimeSpan stalledFor) {
        WebApplicationFactory<Program> host = factory
            .WithWebHostBuilder(builder => builder.ConfigureTestServices(services => services.AddSingleton<ISweepable>(stalled)));
        _ = host.Server;
        _ = Task.Run(() => factory.Time.Advance(SweeperTiming.Period), TestContext.Current.CancellationToken);
        await stalled.Entered;
        factory.Time.Advance(stalledFor - SweeperTiming.Period);
        return host;
    }

    private static async Task<HttpStatusCode> Status(HttpClient client, string path) {
        using HttpResponseMessage response = await client.GetAsync(path, TestContext.Current.CancellationToken);
        return response.StatusCode;
    }
}
