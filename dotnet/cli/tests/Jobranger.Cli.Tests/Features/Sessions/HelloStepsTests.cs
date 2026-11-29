using Jobranger.Cli.Features.Sessions;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Sessions;

public sealed class HelloStepsTests {
    private const string key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA";
    private const string shortKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA";
    private const string looseKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB";
    private const string nonce = "AAAAAAAAAAAAAAAAAAAAAA";
    private const int helloMaxBytes = 4096;
    private const int agentMaxBytes = 256;

    public static TheoryData<string> BrokenSteps() => new() {
        FakeBrowserPeer.Encode("[]"),
        FakeBrowserPeer.Encode("{\"t\":\"offer\",\"cli_static\":\"" + key + "\",\"cli_eph\":\"" + key + "\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"reveal\",\"browser_eph\":\"" + key + "\",\"agent\":\"a\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"abort\",\"x\":\"1\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"reveal\",\"browser_eph\":\"" + key + "\",\"nonce_b\":\"" + nonce + "\",\"agent\":null}"),
        FakeBrowserPeer.Encode("{\"t\":\"abort\",\"t\":\"abort\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"confirm\",\"mac\":\"" + shortKey + "\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"confirm\",\"mac\":\"" + looseKey + "\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"reveal\",\"browser_eph\":\"" + key + "\",\"nonce_b\":\"" + nonce + "\",\"agent\":\"\\ud800\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"abort\"}{}"),
        FakeBrowserPeer.Encode("{\"commit\":\"x\"}"),
        FakeBrowserPeer.Encode("{\"t\":\"abort\"}".PadRight(helloMaxBytes + 1)),
        FakeBrowserPeer.Encode(Utf8Fixtures.WithInvalidByte("{\"t\":\"abort", "\"}")),
        "eyJ0IjoiYWJvcnQifQ==",
        FakeBrowserPeer.Encode(Reveal(new string('a', agentMaxBytes + 1))),
    };

    [Theory]
    [MemberData(nameof(BrokenSteps))]
    public void ShouldRejectStep_WhenJsonBreaksStepRules(string encoded) {
        HandshakeException error = Assert.Throws<HandshakeException>(() => HelloSteps.Parse(encoded));

        Assert.Equal(HandshakeFailure.Step, error.Reason);
    }

    private static string Reveal(string agent) =>
        "{\"t\":\"reveal\",\"browser_eph\":\"" + key + "\",\"nonce_b\":\"" + nonce + "\",\"agent\":\"" + agent + "\"}";
}
