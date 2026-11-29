using System.Net;
using System.Net.Sockets;
using Jobranger.Cli.Http;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Http;

public sealed class SafeHttpTests {
    private const int testTimeoutMs = 10_000;
    private const string redirect = "HTTP/1.1 302 Found\r\nLocation: /next\r\nContent-Length: 0\r\n\r\n";

    private readonly FakeTimeProvider time = new();

    [Fact(Timeout = testTimeoutMs)]
    public async Task ShouldRefuseConnect_WhenHostResolvesToPrivateAddress() {
        using TcpListener listener = new(IPAddress.Loopback, 0);
        listener.Start();
        int port = ((IPEndPoint)listener.LocalEndpoint).Port;
        using HttpClient client = SafeHttp.CreateSourceClient(new HostLimiter(time), time);

        HttpRequestException refused = await Assert.ThrowsAsync<HttpRequestException>(
            () => client.GetAsync(new Uri($"http://localhost:{port}/"), TestContext.Current.CancellationToken));

        Assert.Equal((true, false), (refused.InnerException is RefusedRequestException, listener.Pending()));
    }

    [Fact(Timeout = testTimeoutMs)]
    public async Task ShouldReturnRedirect_WhenServerRedirects() {
        await using RawHttpServer server = new(redirect);
        using HttpClient client = LoopbackClient();

        using HttpResponseMessage response = await client.GetAsync(server.Url("/"), TestContext.Current.CancellationToken);

        Assert.Equal(HttpStatusCode.Found, response.StatusCode);
    }

    private HttpClient LoopbackClient() => SafeHttp.CreateClient(new HostLimiter(time), time, IPAddress.IsLoopback);
}
