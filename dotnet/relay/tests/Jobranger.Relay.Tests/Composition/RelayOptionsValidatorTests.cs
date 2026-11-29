using Jobranger.Relay.Composition;

namespace Jobranger.Relay.Tests.Composition;

public sealed class RelayOptionsValidatorTests {
    private const string shortKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA==";

    private readonly RelayOptionsValidator validator = new();

    [Theory]
    [InlineData(null)]
    [InlineData("")]
    public void ShouldAcceptValidOptions(string? previousHandleKey) {
        RelayOptions options = Valid();
        options.PreviousHandleKey = previousHandleKey;

        bool failed = validator.Validate(null, options).Failed;

        Assert.False(failed);
    }

    public static IEnumerable<TheoryDataRow<Action<RelayOptions>>> WeakKeys() =>
    [
        new(options => options.HandleKey = shortKey) { TestDisplayName = "short handle key" },
        new(options => options.HandleKey = "not base64 at all, but long enough to pass a length check!!") { TestDisplayName = "malformed handle key" },
        new(options => options.PreviousHandleKey = shortKey) { TestDisplayName = "short previous handle key" },
        new(options => options.RedactionKey = shortKey) { TestDisplayName = "short redaction key" },
    ];

    [Theory]
    [MemberData(nameof(WeakKeys))]
    public void ShouldRejectShortOrMalformedHandleKey(Action<RelayOptions> weaken) {
        RelayOptions options = Valid();
        weaken(options);

        bool failed = validator.Validate(null, options).Failed;

        Assert.True(failed);
    }

    [Theory]
    [InlineData("")]
    [InlineData("10.42.0.0/16,not-a-network")]
    public void ShouldRejectMissingOrInvalidProxyNetworks(string networks) {
        RelayOptions options = Valid();
        options.KnownProxyNetworks = networks.Split(',', StringSplitOptions.RemoveEmptyEntries);

        bool failed = validator.Validate(null, options).Failed;

        Assert.True(failed);
    }

    private static RelayOptions Valid() => new() {
        SiteOrigin = "http://localhost:5173",
        HandleKey = RelayFactory.HandleKey,
        RedactionKey = RelayFactory.RedactionKey,
        KnownProxyNetworks = ["10.42.0.0/16"],
    };
}
