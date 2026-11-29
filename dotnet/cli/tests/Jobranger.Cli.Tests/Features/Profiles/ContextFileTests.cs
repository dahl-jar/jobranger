using System.Runtime.Versioning;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;

namespace Jobranger.Cli.Tests.Features.Profiles;

[UnsupportedOSPlatform("windows")]
public sealed class ContextFileTests : IDisposable {
    private readonly TempDir temp = new();
    private readonly string path;

    public ContextFileTests() {
        path = temp.File("context.yaml");
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldLoadSavedContextUnchanged_WhenSaved() {
        UserContext context = new() {
            About = "true",
            Docs = [
                new ContextDoc("doc_notes_md", "notes: 1.md", "Line one\n  Line two – æøå\n\n# not a comment", "2026-10-12"),
                new ContextDoc("doc_null", "null", "123", "2026-10-13"),
                new ContextDoc("doc_tab", "tab.md", "Senior dev\tOslo", "2026-10-14"),
                new ContextDoc("doc_ls", "ls.md", "Built X.\nLed Y.\u2028Shipped Z.", "2026-10-15"),
                new ContextDoc("doc_nel", "nel.md", "Built X.\u0085Led Y.", "2026-10-16"),
            ],
        };
        ProfilesEntry.SaveContext(path, context, NullLogger.Instance);

        UserContext loaded = ProfilesEntry.LoadContext(path);

        Assert.Equal(context.About, loaded.About);
        Assert.Equal(context.Docs, loaded.Docs);
    }

    [Fact]
    public void ShouldWriteOwnerOnlyFile_WhenSaving() {
        ProfilesEntry.SaveContext(path, new UserContext { About = "Notes." }, NullLogger.Instance);

        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }
}
