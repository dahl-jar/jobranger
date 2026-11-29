using Jobranger.Cli.Features.Ads;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;

namespace Jobranger.Cli.Tests.Features.Ads;

public sealed class DuplicatesTests {
    private const string text =
        "vi søker en utvikler som vil bygge tjenester for kundene våre i et team med "
        + "erfarne kolleger der du får ansvar for backend og integrasjoner mot andre "
        + "systemer og jobber tett med produkt og design for å levere løsninger som "
        + "brukes av mange hver dag og du lærer mye om skyplattform drift og kvalitet "
        + "gjennom kodegjennomgang testing og kontinuerlig leveranse til produksjon";
    private const string otherText =
        "org one er et selskap i vekst med kontorer i bergen og oslo vi tilbyr fleksibel arbeidstid gode "
        + "pensjonsordninger og et faglig sterkt miljø med mye kunnskapsdeling på tvers av teamene";
    private const string shortText = "Bygg tjenester i Java og Kotlin for kundene våre.";
    private const string listingUrl = "https://jobs.example.test/ad/";
    private const int textWords = 62;
    private const string longWords =
        "kodegjennomgang kontinuerlig leveranse produksjonsmiljø integrasjonsplattform skyplattformer "
        + "kvalitetssikring systemarkitektur tjenesteutvikling brukeropplevelse driftsovervåking "
        + "sikkerhetsarbeid automatisering dokumentasjon";

    private static readonly string nearCopy = Replaced(textWords / 2, 1);
    private static readonly string looseCopy = Replaced(textWords - 4, 4);
    private static readonly Ad osloListing = Listing("finn:1") with { Location = "Oslo" };
    private static readonly Ad departmentTwin =
        Listing("nav:1") with { Company = "IT, Org One", Location = "Oslo, Oslo" };

    [Fact]
    public void ShouldKeepAdsApart_WhenCompanyDiffers() {
        string[] pastWords = text.Split(' ');
        pastWords[^1] = "drift";
        string[] underWords = longWords.Split(' ')[..12];
        Ad underLeft = Listing("finn:1") with { Title = "Graduate developer", Description = string.Join(' ', underWords) };
        underWords[^1] = "plattform";
        (string Name, Ad Left, Ad Right, bool Same)[] pairs = [
            ("company subset and same title", osloListing, departmentTwin, true),
            ("company differs", Described("finn:1", text), Described("finn:2", text) with { Company = "Org Two AS" }, false),
            ("unrelated description of Org One AS",
                Described("finn:1", text), Described("finn:2", otherText) with { Company = "Org One AS" }, false),
            ("unrelated description of Org One Norge",
                Described("finn:1", text), Described("finn:2", otherText) with { Company = "Org One Norge" }, false),
            ("reworded description", Described("finn:1", text), Described("nav:1", looseCopy), true),
            ("company of noise words",
                Listing("finn:1") with { Company = "Norway Group AS" }, Listing("nav:1") with { Company = "Norway Group AS" }, true),
            ("description overlap past threshold",
                Described("finn:1", text) with { Title = "Graduate developer" },
                Listing("linkedin:1") with { Title = "Turn code into impact", Description = string.Join(' ', pastWords) }, true),
            ("description overlap under threshold",
                underLeft,
                Listing("linkedin:1") with { Title = "Turn code into impact", Description = string.Join(' ', underWords) }, false),
            Titled("fullstack platform differs", "Fullstack Android Developer", "Fullstack iOS Developer", false),
            Titled("language platform differs", "Java/Kotlin-utvikler", ".NET-utvikler", false),
            Titled("mobile platform differs", "Android-utvikler", "iOS-utvikler", false),
            Titled("compound frontend and backend", "Frontendutvikler", "Backendutvikler", false),
            Titled("compound java and kotlin", "Javautvikler", "Kotlinutvikler", false),
            Titled("compound android and ios", "Androidutvikler", "Iosutvikler", false),
            Titled("compound javascript and java", "Javascriptutvikler", "Javautvikler", false),
            Titled("compound title of same role", "Javautvikler", "Java-utvikler", true),
            Titled("title level differs", "Fullstack Engineer", "Senior Fullstack Engineer", false),
            ("other city", Listing("finn:1"), Listing("finn:2") with { Location = "Kongsberg" }, false),
            ("one location empty", Listing("finn:1") with { Location = "" }, departmentTwin, true),
            ("sharp s title",
                Listing("finn:1") with { Title = "Stra\u00DFe-utvikler" }, Listing("nav:1") with { Title = "STRASSE utvikler" }, true),
            ("combining accent title",
                Listing("finn:1") with { Title = "Cafe\u0301 utvikler" }, Listing("nav:1") with { Title = "Cafe utvikler" }, true),
        ];

        Assert.Equal(
            pairs.Select(pair => (pair.Name, pair.Same)),
            pairs.Select(pair => (pair.Name, Duplicates.IsSameVacancy(pair.Left, pair.Right))));
    }

    [Fact]
    public void ShouldGroupTwins_WhenOneHasDepartmentPrefix() {
        Ad finn = Described("finn:1", text) with { Title = "Graduate developer" };
        Ad linkedIn = Listing("linkedin:1") with { Title = "Turn code into impact", Description = nearCopy };
        Ad complete = Listing("finn:1") with { Title = "Utvikler", Description = text[..130] };
        Ad cut = Listing("nav:1") with { Title = "Konsulent", Description = text[..119] };
        Dictionary<string, Ad> unordered = new() {
            ["finn:1"] = Listing("finn:1") with { Location = "" },
            ["finn:2"] = Listing("finn:2") with { Location = "Oslo" },
            ["finn:3"] = Listing("finn:3"),
        };
        Ad canonicalRight = Listing("nav:1") with { Company = "Org Two AS", Url = "https://www.example.test/job/1" };
        Ad orgTwo = Listing("nav:1") with { Company = "Org Two AS" };
        (string Name, Ad[] Ads, string Expected)[] cases = [
            ("department prefix", [osloListing, Listing("finn:2") with { Company = "Org Two AS" }, departmentTwin],
                "finn:1,nav:1 | finn:2"),
            ("near copy", [finn, linkedIn], "finn:1,linkedin:1"),
            ("ratio under threshold", [finn, linkedIn with { Description = looseCopy }], "finn:1 | linkedin:1"),
            ("locations differ", [finn, linkedIn with { Location = "Bergen, Vestland" }], "finn:1 | linkedin:1"),
            ("companies differ", [finn, linkedIn with { Company = "Org Two AS" }], "finn:1 | linkedin:1"),
            ("roles differ",
                [Listing("finn:1") with { Title = "Android Developer", Description = text },
                    Listing("finn:2") with { Title = "iOS Developer", Description = nearCopy }],
                "finn:1 | finn:2"),
            ("slogan titles",
                [Listing("finn:1") with { Title = "Bli med på laget!", Description = text + " android" },
                    Listing("finn:2") with { Title = "Vil du bygge apper med oss?", Description = text + " ios" }],
                "finn:1 | finn:2"),
            ("short shared description",
                [Listing("finn:1") with { Title = "Utvikler", Description = shortText },
                    Listing("nav:1") with { Title = "Konsulent", Description = shortText }],
                "finn:1 | nav:1"),
            ("one short description, short first", [cut, complete], "finn:1 | nav:1"),
            ("one short description, short last", [complete, cut], "finn:1 | nav:1"),
            ("input order one", [unordered["finn:1"], unordered["finn:2"], unordered["finn:3"]], "finn:1,finn:2,finn:3"),
            ("input order two", [unordered["finn:2"], unordered["finn:3"], unordered["finn:1"]], "finn:1,finn:2,finn:3"),
            ("similar titles",
                [Listing("finn:1") with { Title = "Backend Utvikler" }, Listing("finn:2") with { Title = "Backend Utviklere" }],
                "finn:1 | finn:2"),
            ("canonical url with query",
                [Listing("finn:1") with { Url = "HTTPS://WWW.Example.TEST/job/1/?utm_source=feed&utm_medium=x#a" }, canonicalRight],
                "finn:1,nav:1"),
            ("canonical url with space",
                [Listing("finn:1") with { Url = " https://www.example.test/job/1" }, canonicalRight], "finn:1,nav:1"),
            ("empty urls", [Listing("finn:1") with { Url = "" }, orgTwo with { Url = "" }], "finn:1 | nav:1"),
            ("urls differ in query",
                [Listing("finn:1") with { Url = "https://ats.example.test/apply?id=1&utm_source=feed" },
                    orgTwo with { Url = "https://ats.example.test/apply?id=2" }],
                "finn:1 | nav:1"),
        ];

        Assert.Equal(
            cases.Select(item => (item.Name, item.Expected)),
            cases.Select(item => (item.Name, Flat(Duplicates.Group(item.Ads)))));
    }

    [Theory]
    [InlineData("Virksomhetsteknologi, Org One", "Org One", true)]
    [InlineData("Org One Services", "IT, Org One", true)]
    [InlineData("Org One Norge", "Org One", true)]
    [InlineData("Org One avd Bergen", "Org One avd Oslo", true)]
    [InlineData("Agency AS", "Org One via Agency AS", false)]
    [InlineData("AS", "AS", false)]
    [InlineData("IT, AB", "AB", false)]
    public void ShouldNotMatchCompany_WhenTokensAreNotSubset(string left, string right, bool match) {
        Assert.Equal(match, Duplicates.CompaniesMatch(left, right));
    }

    [Fact]
    public void ShouldSplitOutTwins_WhenVacancyWasReported() {
        Ad reported = Listing("finn:1");
        Ad twin = departmentTwin with { Location = "Bergen" };
        Ad fresh = Listing("nav:10") with { Company = "Org Two AS" };

        (IReadOnlyList<Ad> remaining, IReadOnlyList<string> covered) =
            Duplicates.SplitReported([twin, fresh], [reported, Listing("finn:7") with { Company = "Org Three AS" }]);

        Assert.Equal(["nav:10"], remaining.Select(ad => ad.Id));
        Assert.Equal(["nav:1"], covered);
    }

    private static string Replaced(int start, int count) {
        string[] words = text.Split(' ');
        Array.Fill(words, "plattform", start, count);
        return string.Join(' ', words);
    }

    private static Ad Listing(string id) => Primary with { Id = id, Url = listingUrl + id };

    private static Ad Described(string id, string description) => Listing(id) with { Description = description };

    private static (string Name, Ad Left, Ad Right, bool Same) Titled(string name, string leftTitle, string rightTitle, bool same) =>
        (name, Described("finn:1", text) with { Title = leftTitle }, Described("finn:2", text) with { Title = rightTitle }, same);

    private static string Flat(IReadOnlyList<IReadOnlyList<Ad>> groups) => string.Join(
        " | ",
        groups.Select(group => string.Join(',', group.Select(ad => ad.Id).Order(StringComparer.Ordinal)))
            .Order(StringComparer.Ordinal));
}
