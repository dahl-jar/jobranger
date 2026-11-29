using System.Buffers.Text;
using System.Text;
using Jobranger.Cli.Features.Sessions;
using Jobranger.Cli.Tests.Mocks;
using NSec.Cryptography;
using SessionsEntry = Jobranger.Cli.Features.Sessions.Sessions;

namespace Jobranger.Cli.Tests.Features.Sessions;

public sealed class CliHandshakeTests : IDisposable {
    private const int keyBytes = 32;
    private readonly Key cliStatic = Key.Create(KeyAgreementAlgorithm.X25519);

    public void Dispose() => cliStatic.Dispose();

    [Fact]
    public void ShouldReproduceVector_WhenInputsComeFromSessionV1() {
        using Key vectorStatic = SessionVector.PrivateKey(SessionVector.CliStaticLabel);
        using FakeBrowserPeer peer = SessionVector.Peer();
        using CliHandshake handshake = new(
            vectorStatic,
            SessionVector.ShortValue(SessionVector.SidLabel),
            Handshakes.Parse<HelloSteps.Commit>(peer.Commit()),
            SessionVector.PrivateKey(SessionVector.CliEphemeralLabel));

        HelloSteps.Offer offer = handshake.Offer();
        peer.ReadOffer(HelloSteps.Encode(offer));
        HelloSteps.Confirm confirm = handshake.OnReveal(Handshakes.Parse<HelloSteps.Reveal>(peer.Reveal()));
        using LinkSession session = handshake.OnConfirm(Handshakes.Parse<HelloSteps.Confirm>(peer.Confirm()));
        (long seq, string ciphertext) = session.Seal(Encoding.UTF8.GetBytes(SessionVector.Text("frame_plaintext")));

        Assert.Equal(SessionVector.Bytes("cli_static_public"), offer.CliStatic);
        Assert.Equal(SessionVector.Bytes("cli_eph_public"), offer.CliEph);
        Assert.Equal(SessionVector.Bytes("confirm_cli"), confirm.Mac);
        Assert.Equal(SessionVector.Words(), handshake.Words);
        Assert.Equal((SessionVector.Number("frame_seq"), SessionVector.Text("frame_ciphertext")), (seq, ciphertext));
    }

    [Fact]
    public void ShouldAbort_WhenRevealDiffersFromCommit() {
        using FakeBrowserPeer peer = new();
        using CliHandshake handshake = Handshakes.Offered(cliStatic, peer);
        HelloSteps.Reveal other = Handshakes.Parse<HelloSteps.Reveal>(peer.Reveal("Chrome on Linux"));

        HandshakeFailure reason = Failure(() => handshake.OnReveal(other));

        Assert.Equal(HandshakeFailure.Commit, reason);
    }

    [Fact]
    public void ShouldAbort_WhenSharedSecretIsAllZero() {
        using FakeBrowserPeer peer = new() { EphemeralPublic = new byte[keyBytes] };
        using CliHandshake handshake = Handshakes.Offered(cliStatic, peer);

        HandshakeFailure reason = Failure(() => handshake.OnReveal(Handshakes.Parse<HelloSteps.Reveal>(peer.Reveal())));

        Assert.Equal(HandshakeFailure.Zero, reason);
    }

    [Fact]
    public void ShouldAbort_WhenBrowserMacIsBad() {
        using FakeBrowserPeer peer = new();
        using CliHandshake handshake = Revealed(peer);
        HelloSteps.Confirm bad = Handshakes.Parse<HelloSteps.Confirm>(peer.Confirm(new byte[keyBytes]));

        HandshakeFailure reason = Failure(() => handshake.OnConfirm(bad));

        Assert.Equal(HandshakeFailure.Mac, reason);
    }

    private CliHandshake Revealed(FakeBrowserPeer peer) {
        CliHandshake handshake = Handshakes.Offered(cliStatic, peer);
        _ = handshake.OnReveal(Handshakes.Parse<HelloSteps.Reveal>(peer.Reveal()));
        return handshake;
    }

    private static HandshakeFailure Failure(Func<object> step) => Assert.Throws<HandshakeException>(step).Reason;
}
