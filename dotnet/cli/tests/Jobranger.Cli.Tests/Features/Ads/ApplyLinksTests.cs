using System.IO.Pipelines;
using System.Net;
using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Http;
using Jobranger.Cli.Tests.Http;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Features.Ads;

[UnsupportedOSPlatform("windows")]
public sealed class ApplyLinksTests {
    private const string expiredMarker = "status:\"EXPIRED\"";
    private const string stoppedMarker = "status:\"STOPPED\"";
    private const int testTimeoutMs = 10_000;
    private const string retryAfterHeader = "Retry-After";
    private const string longRetryAfter = "100000";

    private static readonly TimeSpan checkDeadline = TimeSpan.FromSeconds(30);
    private static readonly TimeSpan dripGap = TimeSpan.FromSeconds(10);
    private static readonly TimeSpan settle = TimeSpan.FromSeconds(5);

    [Theory]
    [InlineData(RunFixtures.ApplyUrl, HttpStatusCode.NotFound, null, nameof(ApplyStatus.Expired))]
    [InlineData(RunFixtures.ApplyUrl, HttpStatusCode.Gone, null, nameof(ApplyStatus.Expired))]
    [InlineData(RunFixtures.ApplyUrl, HttpStatusCode.BadRequest, null, nameof(ApplyStatus.Unknown))]
    [InlineData(RunFixtures.ApplyUrl, HttpStatusCode.Forbidden, null, nameof(ApplyStatus.Unknown))]
    [InlineData("https://thehub.io/jobs/1", HttpStatusCode.OK, "<script>{" + expiredMarker + "}</script>", nameof(ApplyStatus.Expired))]
    [InlineData("https://www.thehub.io/jobs/1", HttpStatusCode.OK, "<script>{" + stoppedMarker + "}</script>", nameof(ApplyStatus.Expired))]
    [InlineData("https://thehub.io/jobs/1", HttpStatusCode.OK, expiredMarker, nameof(ApplyStatus.Expired))]
    [InlineData(RunFixtures.ApplyUrl, HttpStatusCode.OK, "<script>{" + expiredMarker + "}</script>", nameof(ApplyStatus.Active))]
    public async Task ShouldReturnUnknown_WhenPageAnswersError(string url, HttpStatusCode code, string? html, string expected) {
        FakeSourceHandler handler = new(_ => html is null ? new HttpResponseMessage(code) : Page(html));

        ApplyStatus status = await CheckAsync(handler, url);

        Assert.Equal(Enum.Parse<ApplyStatus>(expected), status);
    }

    [Fact(Timeout = testTimeoutMs)]
    public async Task ShouldReturnUnknown_WhenBodyDripsPastDeadline() {
        FakeTimeProvider stalledTime = new();
        FakeTimeProvider dripTime = new();
        FakeTimeProvider retryTime = new();
        FakeSourceHandler inner = new(_ => Unavailable());
        using HttpClient client = new(new HostLimitHandler(new HostLimiter(retryTime), retryTime) { InnerHandler = inner });

        ((bool Early, bool OnTime) Timing, ApplyStatus Status) stalled = await CheckUntilDeadlineAsync(stalledTime, OpenBody);
        ((bool Early, bool OnTime) Timing, ApplyStatus Status) dripping =
            await CheckUntilDeadlineAsync(dripTime, () => DripBody(dripTime));
        ApplyStatus retryLater = await ApplyLinks.CheckAsync(
            client, RunFixtures.ApplyUrl, retryTime, TestContext.Current.CancellationToken)
            .WaitAsync(settle, TestContext.Current.CancellationToken);

        Assert.Equal(
            (((false, true), ApplyStatus.Unknown), ((false, true), ApplyStatus.Unknown), ApplyStatus.Unknown),
            (stalled, dripping, retryLater));
    }

    private static async Task<ApplyStatus> CheckAsync(HttpMessageHandler handler, string url) {
        using HttpClient client = new(handler);
        return await ApplyLinks.CheckAsync(client, url, TimeProvider.System, TestContext.Current.CancellationToken);
    }

    private static async Task<((bool Early, bool OnTime) Timing, ApplyStatus Status)> CheckUntilDeadlineAsync(
        FakeTimeProvider time, Func<HttpResponseMessage> answer) {
        using SemaphoreSlim requested = new(0);
        FakeSourceHandler handler = new(_ => {
            requested.Release();
            return answer();
        });
        using HttpClient client = new(handler);
        Task<ApplyStatus> check = ApplyLinks.CheckAsync(client, RunFixtures.ApplyUrl, time, TestContext.Current.CancellationToken);
        await requested.WaitAsync(TestContext.Current.CancellationToken);

        (bool Early, bool OnTime) timing = await LimiterTiming.StateAroundAsync(time, check, checkDeadline);
        return (timing, await check);
    }

    private static HttpResponseMessage OpenBody() =>
        new(HttpStatusCode.OK) { Content = new StreamContent(new Pipe().Reader.AsStream()) };

    private static HttpResponseMessage DripBody(TimeProvider time) {
        Pipe pipe = new();
        _ = DripAsync(pipe.Writer, time);
        return new HttpResponseMessage(HttpStatusCode.OK) { Content = new StreamContent(pipe.Reader.AsStream()) };
    }

    private static async Task DripAsync(PipeWriter writer, TimeProvider time) {
        while (true) {
            await Task.Delay(dripGap, time);
            await writer.WriteAsync(new byte[] { 0 });
        }
    }

    private static HttpResponseMessage Unavailable() {
        HttpResponseMessage response = new(HttpStatusCode.ServiceUnavailable);
        response.Headers.Add(retryAfterHeader, longRetryAfter);
        return response;
    }

    private static HttpResponseMessage Page(string html) =>
        new(HttpStatusCode.OK) { Content = new ByteArrayContent(Encoding.UTF8.GetBytes(html)) };
}
