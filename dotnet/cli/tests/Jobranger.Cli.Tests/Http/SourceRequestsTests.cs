using System.Net;
using Jobranger.Cli.Http;

namespace Jobranger.Cli.Tests.Http;

public sealed class SourceRequestsTests {
    private const long tenMebibytes = 10 * 1024 * 1024;
    private const long hostileBodyBytes = 400L * 1024 * 1024;
    private const int readBufferBytes = 81920;
    private const string tokenHeader = "Authorization";
    private const string token = "Bearer token-one";

    private static readonly Uri start = new("https://jobs.example.test/feed");
    private static readonly byte[] page = "{\"ads\":[]}"u8.ToArray();

    [Fact]
    public async Task ShouldStopReading_WhenBodyPassesTenMebibytes() {
        LargeBodyStream body = new(hostileBodyBytes);
        FakeSourceHandler handler = new(_ => new HttpResponseMessage(HttpStatusCode.OK) {
            Content = new StreamContent(body),
        });

        await Assert.ThrowsAsync<BodyTooLargeException>(() => GetAsync(handler));

        Assert.InRange(body.Served, tenMebibytes, tenMebibytes + readBufferBytes);
    }

    [Fact]
    public async Task ShouldNotRetry_WhenSchemeIsUnsupported() {
        FakeSourceHandler handler = new(_ => Redirect("file:///etc/passwd"));

        await Assert.ThrowsAsync<RefusedRequestException>(() => GetAsync(handler));

        Assert.Single(handler.Urls);
    }

    [Theory]
    [InlineData("https://other.example.test/feed")]
    [InlineData("http://jobs.example.test/feed")]
    public async Task ShouldDropHeaders_WhenRedirectLeavesOrigin(string location) {
        FakeSourceHandler handler = new(index => index == 0 ? Redirect(location) : Ok());

        await GetWithTokenAsync(handler);

        Assert.False(handler.Headers[1].ContainsKey(tokenHeader));
    }

    private static async Task<SourceResponse> GetAsync(FakeSourceHandler handler) {
        using HttpClient client = new(handler);
        return await SourceRequests.GetAsync(client, start, new SourceRequestOptions(), TestContext.Current.CancellationToken);
    }

    private static async Task GetWithTokenAsync(FakeSourceHandler handler) {
        SourceRequestOptions options = new() { Headers = new Dictionary<string, string> { [tokenHeader] = token } };
        using HttpClient client = new(handler);
        await SourceRequests.GetAsync(client, start, options, TestContext.Current.CancellationToken);
    }

    private static HttpResponseMessage Ok() => new(HttpStatusCode.OK) { Content = new ByteArrayContent(page) };

    private static HttpResponseMessage Redirect(string location) {
        HttpResponseMessage response = new(HttpStatusCode.Found);
        response.Headers.Location = new Uri(location, UriKind.RelativeOrAbsolute);
        return response;
    }
}
