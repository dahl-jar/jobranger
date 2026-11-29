using Jobranger.Cli.Features.Delivery;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Features.Delivery;

public sealed class SmtpSenderTests {
    private const string user = "user";
    private const string password = "pass-1234";
    private const string startTls = "STARTTLS";
    private const string authPlain = "AUTH PLAIN";

    private readonly FakeTimeProvider time = AdFixtures.Clock();

    [Fact]
    public async Task ShouldRefuseSend_WhenServerLacksStarttls() {
        await using FakeSmtpServer server = FakeSmtpServer.Accepting("8BITMIME");

        SendFailure? failure = await SendAsync(server.Url("smtp"), user, password);

        Assert.Equal(SendFailureKind.NoStarttls, failure?.Kind);
        Assert.DoesNotContain(server.Commands, command => command.StartsWith("MAIL", StringComparison.Ordinal));
        Assert.DoesNotContain(server.Commands, command => command.StartsWith("AUTH", StringComparison.Ordinal));
    }

    [Fact]
    public async Task ShouldRefuseCertificate_WhenServerIsNotTrusted() {
        await using FakeSmtpServer server = FakeSmtpServer.Accepting(startTls, authPlain);

        SendFailure? failure = await SendAsync(server.Url("smtp"), user, password, DeliveryTransport.Production);

        Assert.Equal(SendFailureKind.TlsCertificate, failure?.Kind);
        Assert.Contains("127.0.0.1", failure?.Reason, StringComparison.Ordinal);
        Assert.DoesNotContain(server.Commands, command => command.StartsWith("AUTH", StringComparison.Ordinal));
    }

    [Fact]
    public async Task ShouldStopSend_WhenSlowServerPasses120Seconds() {
        await using FakeSmtpServer server = FakeSmtpServer.SlowlyAccepting(() => time.Advance(DeliveryFixtures.SlowAnswer));

        SendFailure? failure = await SendAsync(server.Url("smtp"));

        Assert.Equal(SendFailureKind.SmtpTooSlow, failure?.Kind);
        Assert.DoesNotContain("DATA", server.Commands);
    }

    private Task<SendFailure?> SendAsync(
        string url,
        string? login = null,
        string? secret = null,
        DeliveryTransport? transport = null) =>
        new SmtpSender(url, login, secret, transport ?? SmtpCertificates.Trusting, new EnglishMessages(), time).SendAsync(
            DeliveryFixtures.Rendered, DeliveryFixtures.Addresses, TestContext.Current.CancellationToken)
            .WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken);
}
