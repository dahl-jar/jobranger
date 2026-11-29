using Jobranger.Cli.Features.Delivery;
using Jobranger.Cli.Features.Digest;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Delivery;

public sealed class IdempotencyKeyTests {
    private const long runId = 7;
    private const string changed = "changed";

    private static readonly RenderedDigest baseDigest = new("Subject", "<p>html</p>", "text", []);

    [Theory]
    [InlineData("run")]
    [InlineData("subject")]
    [InlineData("text")]
    [InlineData("html")]
    [InlineData("sender")]
    [InlineData("to")]
    public void ShouldChangeKey_WhenOnePartChanges(string part) {
        string original = IdempotencyKey.For(runId, baseDigest, DeliveryFixtures.Addresses);

        string key = IdempotencyKey.For(
            part == "run" ? runId + 1 : runId,
            baseDigest with {
                Subject = part == "subject" ? changed : baseDigest.Subject,
                Text = part == "text" ? changed : baseDigest.Text,
                Html = part == "html" ? changed : baseDigest.Html,
            },
            DeliveryFixtures.Addresses with {
                Sender = part == "sender" ? changed : DeliveryFixtures.Addresses.Sender,
                To = part == "to" ? changed : DeliveryFixtures.Addresses.To,
            });

        Assert.NotEqual(original, key);
    }

}
