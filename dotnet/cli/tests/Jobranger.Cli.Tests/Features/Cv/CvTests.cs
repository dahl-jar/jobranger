using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Features.Cv;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Tests.Mocks;
using CvEntry = Jobranger.Cli.Features.Cv.Cv;

namespace Jobranger.Cli.Tests.Features.Cv;

[UnsupportedOSPlatform("windows")]
public sealed class CvTests : IDisposable {
    private const int busyOperations = 1_000_000;

    private static readonly TimeSpan shortDeadline = TimeSpan.FromSeconds(1);
    private static readonly TimeSpan workerDeadline = TimeSpan.FromSeconds(30);

    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public async Task ShouldThrowUnsupportedType_WhenWebsiteUploadsDocx() {
        byte[] data = CvFixtures.Docx(CvFixtures.Document(CvFixtures.Paragraph(CvFixtures.LongLine)));
        CvEntry cv = FakeCv();

        string? reason = await CvFixtures.ReasonAsync(() => cv.TextFromUploadAsync("cv.docx", data, Token()));

        Assert.Equal(CvUnreadableException.UnsupportedType, reason);
    }

    [Fact]
    public async Task ShouldExtractText_WhenPdfHasTextLayer() {
        string text = await RealCv(workerDeadline).ExtractTextAsync(CvFixtures.CvPdf, Token());

        Assert.Contains("java_project", text, StringComparison.Ordinal);

        byte[] busyPage = CvFixtures.FlateStream(Encoding.ASCII.GetBytes(
            CvFixtures.PdfTextLine + string.Concat(Enumerable.Repeat("0 0 Td\n", busyOperations))));
        byte[] data = CvFixtures.Pdf([.. Enumerable.Repeat(busyPage, PdfText.MaxPages)]);

        string? reason = await CvFixtures.ReasonAsync(() => RealCv(shortDeadline).TextFromUploadAsync("cv.pdf", data, Token()));

        Assert.Equal(CvUnreadableException.TooLarge, reason);
    }

    private static CancellationToken Token() => TestContext.Current.CancellationToken;

    private CvEntry FakeCv(string? reply = null) => new(Worker(new FakeChildProcessRunner(reply ?? CvFixtures.ValidReply), workerDeadline));

    private CvEntry RealCv(TimeSpan deadline) => new(CvFixtures.Runner(
        new ChildProcessRunner(), CvFixtures.Muxer, [CvFixtures.WorkerDll], temp.Path, deadline, Environment.GetEnvironmentVariables()));

    private CvWorkerRunner Worker(IChildProcessRunner runner, TimeSpan deadline) =>
        CvFixtures.Runner(runner, "/bin/sh", [], temp.Path, deadline);
}
