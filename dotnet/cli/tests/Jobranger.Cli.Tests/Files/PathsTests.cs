using Jobranger.Cli.Files;

namespace Jobranger.Cli.Tests.Files;

public sealed class PathsTests {
    private const string home = "/home/user";

    [Fact]
    public void ShouldPreferProductDirEnv_WhenXdgIsAlsoSet() {
        Paths paths = new(new Dictionary<string, string> {
            ["HOME"] = home,
            ["JOBRANGER_CONFIG_DIR"] = "/own",
            ["XDG_CONFIG_HOME"] = "/xdg",
        });

        Paths xdgOnly = new(new Dictionary<string, string> { ["HOME"] = home, ["XDG_CONFIG_HOME"] = "/xdg" });

        Assert.Equal(["/own", "/xdg/jobranger"], [paths.ConfigDir(), xdgOnly.ConfigDir()]);
    }
}
