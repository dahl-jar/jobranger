using Jobranger.Cli.Files;

namespace Jobranger.Cli.Tests.Files;

public sealed class PathsTests {
    private const string home = "/home/user";

    [Theory]
    [InlineData("JOBRANGER_CONFIG_DIR", "XDG_CONFIG_HOME", "config")]
    [InlineData("JOBRANGER_DATA_DIR", "XDG_DATA_HOME", "data")]
    [InlineData("JOBRANGER_STATE_DIR", "XDG_STATE_HOME", "state")]
    public void ShouldPreferProductDirEnv_WhenXdgIsAlsoSet(string productVariable, string xdgVariable, string kind) {
        Paths paths = new(new Dictionary<string, string> {
            ["HOME"] = home,
            [productVariable] = "/own",
            [xdgVariable] = "/xdg",
        });

        Paths xdgOnly = new(new Dictionary<string, string> { ["HOME"] = home, [xdgVariable] = "/xdg" });

        Assert.Equal(["/own", "/xdg/jobranger"], [Dir(paths, kind), Dir(xdgOnly, kind)]);
    }

    [Fact]
    public void ShouldUseLocalShareAndState_WhenOnLinux() {
        Paths set = new(new Dictionary<string, string> {
            ["JOBRANGER_CONFIG_DIR"] = "/config",
            ["JOBRANGER_DATA_DIR"] = "/data",
            ["JOBRANGER_STATE_DIR"] = "/state",
        });
        string[] files = [
            set.ConfigPath(), set.ProfilePath(), set.ContextPath(), set.DbPath(), set.RunLockPath(), set.LogDir(),
        ];
        Assert.Equal(
            [
                "/config/config.yaml", "/config/profile.yaml", "/config/context.yaml", "/data/jobranger.db",
                "/state/run.lock", "/state/logs",
            ],
            files);
        Assert.SkipUnless(OperatingSystem.IsLinux(), "Linux layout");

        string[] dirs = PlatformDirs();

        Assert.Equal(
            ["/home/user/.config/jobranger", "/home/user/.local/share/jobranger", "/home/user/.local/state/jobranger"],
            dirs);
    }

    private static string[] PlatformDirs() {
        Paths paths = new(new Dictionary<string, string> { ["HOME"] = home });
        return [paths.ConfigDir(), paths.DataDir(), paths.StateDir()];
    }

    private static string Dir(Paths paths, string kind) => kind switch {
        "config" => paths.ConfigDir(),
        "data" => paths.DataDir(),
        _ => paths.StateDir(),
    };
}
