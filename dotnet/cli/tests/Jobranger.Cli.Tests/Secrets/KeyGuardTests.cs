using System.Globalization;
using Jobranger.Cli.Secrets;

namespace Jobranger.Cli.Tests.Secrets;

public sealed class KeyGuardTests {
    private const string key = "sk-fake-0000-test-key-1234";
    private const string underscoreKey = "sk_fake_0000_road_key_1234";
    private const int fullwidthOffset = 0xFEE0;
    private const int mathBoldSmallA = 0x1D41A;
    private const int mathBoldZero = 0x1D7CE;

    public static TheoryData<string, string> KeyFragments => new() {
        { "bad " + key, key },
        { "bad SK-FAKE-0000-TEST-KEY-1234", key },
        { "bad sk%2Dfake%2D0000%2Dtest%2Dkey%2D1234", key },
        { "bad sk%252Dfake%252D0000%252Dtest%252Dkey%252D1234", key },
        { "bad sk&#45;fake&#45;0000&#45;test&#45;key&#45;1234", key },
        { "bad sk-fake-00 00-test-k ey-1234", key },
        { "bad test-key-1234", key },
        { "bad fake-0000-test", key },
        { "bad &#115&#107&#45&#102&#97&#107&#101&#45&#48&#48&#48&#48&#45&#116&#101&#115&#116&#45&#107&#101&#121&#45&#49&#50&#51&#52", key },
        { "bad sk-fak&#x65-0000&#x2dtest&#x2dkey-1234", key },
        { "bad sk-fa&kopf;e-0000-t&eopf;st-key-1234", key },
        { "bad sk&lowbar;fake&lowbar;0000&lowbar;road&lowbar;key&lowbar;1234", underscoreKey },
        { "bad sk_f&ordfke_0000_r&ordmad_key_1234", underscoreKey },
        { "bad " + string.Concat(key.Select(character => (char)(character + fullwidthOffset))), key },
        { "bad " + string.Concat(key.Select(MathBold)), key },
        { "Invalid key " + JsonEscaped(key), key },
        { "Invalid key " + JsonEscaped(string.Concat(key.Select(MathBold))), key },
    };

    [Theory]
    [MemberData(nameof(KeyFragments))]
    public void ShouldDropDetail_WhenItHoldsKeyFragment(string detail, string secret) {
        string? cleaned = KeyGuard.Clean(detail, secret);

        Assert.Null(cleaned);
    }

    private static string JsonEscaped(string text) =>
        string.Concat(text.Select(unit => string.Create(CultureInfo.InvariantCulture, $"\\u{(int)unit:X4}")));

    private static string MathBold(char character) => character switch {
        >= 'a' and <= 'z' => char.ConvertFromUtf32(mathBoldSmallA + character - 'a'),
        >= '0' and <= '9' => char.ConvertFromUtf32(mathBoldZero + character - '0'),
        _ => new string(character, 1),
    };
}
