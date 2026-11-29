using System.Runtime.Versioning;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests;

[UnsupportedOSPlatform("windows")]
public sealed class CliServicesTests : IDisposable {
    private const string stateDirVariable = "JOBRANGER_STATE_DIR";
    private const string configNotYaml = "not-yaml";
    private const string configUnreadable = "unreadable";
    private const string logDirUnreadable = "log-dir";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly FakeTimeProvider time = new(new DateTimeOffset(2026, 9, 16, 8, 0, 0, TimeSpan.Zero));

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Theory]
    [InlineData(configNotYaml)]
    [InlineData(configUnreadable)]
    [InlineData(logDirUnreadable)]
    public void ShouldUseLocaleLanguage_WhenConfigIsNotYaml(string breakage) {
        Break(breakage);

        CliServices services = Create(Locales.Norwegian);

        if (breakage == logDirUnreadable) {
            File.SetUnixFileMode(LogFile(""), FileModes.OwnerOnlyDir);
        }

        Assert.IsType<NorwegianMessages>(services.Messages);
    }

    private void Break(string breakage) {
        string configPath = temp.File("config.yaml");
        switch (breakage) {
            case configNotYaml:
                File.WriteAllText(configPath, "language: en\nname: a: b\n");
                break;
            case configUnreadable:
                File.WriteAllText(configPath, "language: en\n");
                File.SetUnixFileMode(configPath, UnixFileMode.None);
                break;
            default:
                Directory.CreateDirectory(LogFile(""));
                File.SetUnixFileMode(LogFile(""), UnixFileMode.None);
                break;
        }
    }

    private string LogFile(string name) => Path.TrimEndingDirectorySeparator(Path.Combine(temp.Path, "state", "logs", name));

    private CliServices Create(string lang) => CliServices.Create(
        time,
        console.Console,
        console.Console,
        new Dictionary<string, string> {
            [Locales.LangVariable] = lang,
            [Locales.ConfigDirVariable] = temp.Path,
            [stateDirVariable] = Path.Combine(temp.Path, "state"),
        });
}
