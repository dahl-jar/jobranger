using System.Net;
using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Delivery;
using Jobranger.Cli.Tests.Http;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Features.Delivery;

public sealed class ResendSenderTests {
    private const string idempotencyKey = "key-1";

    private readonly FakeTimeProvider time = AdFixtures.Clock();

    [Fact]
    public async Task ShouldPostDigest_WhenKeyIsGiven() {
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);

        SendFailure? failure = await SendAsync(handler);

        Assert.Null(failure);
        SentRequest sent = handler.Last;
        JsonNode body = JsonNode.Parse(sent.Text)!;
        Assert.Equal("https://api.resend.com/emails", sent.Uri.AbsoluteUri);
        Assert.Equal("Bearer " + DeliveryFixtures.ResendKey, sent.Header("Authorization"));
        Assert.Equal(idempotencyKey, sent.Header("Idempotency-Key"));
        Assert.Equal("close", sent.Header("Connection"));
        Assert.Equal(DeliveryFixtures.Addresses.Sender, (string?)body["from"]);
        Assert.Equal(DeliveryFixtures.Address, (string?)body["to"]![0]);
        Assert.Equal(DeliveryFixtures.Rendered.Subject, (string?)body["subject"]);
        Assert.Equal(DeliveryFixtures.Rendered.Html, (string?)body["html"]);
        Assert.Equal(DeliveryFixtures.Rendered.Text, (string?)body["text"]);
    }

    [Theory]
    [InlineData("re_a b")]
    [InlineData("re_a~b")]
    public async Task ShouldSendKey_WhenItHasOnlyPrintableAscii(string key) {
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);

        SendFailure? failure = await SendWithAsync(Sender(() => handler, key), TestContext.Current.CancellationToken);

        Assert.Null(failure);
        Assert.Equal("Bearer " + key, handler.Last.Header("Authorization"));
    }

    [Theory]
    [InlineData("re_é")]
    [InlineData("re_\n")]
    public async Task ShouldRefuseKey_WhenKeyHasHiddenCharacters(string key) {
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);

        SendFailure? failure = await SendWithAsync(Sender(() => handler, key), TestContext.Current.CancellationToken);

        Assert.Equal(SendFailureKind.UnusableResendKey, failure?.Kind);
        Assert.Empty(handler.Requests);
    }

    [Fact]
    public async Task ShouldStopSend_WhenAnswerDripsPast120Seconds() {
        FakeApiHandler handler = new((_, _) => Task.FromResult(new HttpResponseMessage(HttpStatusCode.UnprocessableContent) {
            Content = new StreamContent(new DripStream(time, DeliveryFixtures.SlowAnswer)),
        }));

        DateTimeOffset started = time.GetUtcNow();

        SendFailure? failure = await SendAsync(handler);

        Assert.Equal(SendFailureKind.ResendTooSlow, failure?.Kind);
        Assert.Contains("120 s", failure?.Reason, StringComparison.Ordinal);
        Assert.InRange(time.GetUtcNow() - started, SendLimits.Deadline, SendLimits.Deadline + SendLimits.Operation);
    }

    [Fact]
    public async Task ShouldNotFollowRedirect_WhenProductionHandlerGets307() {
        await using RawHttpServer server = new(
            "HTTP/1.1 307 Temporary Redirect\r\nLocation: http://127.0.0.1:1/next\r\nContent-Length: 0\r\n\r\n");
        using HttpClient client = new(DeliveryTransport.Production.CreateResendHandler());

        using HttpResponseMessage response = await client.GetAsync(server.Url("/"), TestContext.Current.CancellationToken);

        Assert.Equal(HttpStatusCode.TemporaryRedirect, response.StatusCode);
    }

    private ResendSender Sender(Func<HttpMessageHandler> create, string apiKey = DeliveryFixtures.ResendKey) =>
        new(apiKey, idempotencyKey, DeliveryTransport.Production with { CreateResendHandler = create }, new EnglishMessages(), time);

    private Task<SendFailure?> SendAsync(FakeApiHandler handler) =>
        SendWithAsync(Sender(() => handler), TestContext.Current.CancellationToken);

    private static Task<SendFailure?> SendWithAsync(ResendSender sender, CancellationToken cancellationToken) =>
        sender.SendAsync(DeliveryFixtures.Rendered, DeliveryFixtures.Addresses, cancellationToken)
            .WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken);
}
