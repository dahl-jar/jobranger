using System.Text.Json.Nodes;

namespace Jobranger.Messaging.Tests.Payloads;

public static class PayloadFixtures {
    private static readonly string messages = Path.Combine(AppContext.BaseDirectory, "TestData", "Messages");
    private static readonly string goldenFolder = Path.Combine(messages, "fixtures", "payload");
    private static readonly string invalidFolder = Path.Combine(messages, "fixtures", "payload-invalid");

    public static TheoryData<string> GoldenNames => Names(goldenFolder);

    public static TheoryData<string> InvalidNames => Names(invalidFolder);

    public static JsonObject Schema => JsonNode.Parse(File.ReadAllText(Path.Combine(messages, "payload.schema.json")))!.AsObject();

    public static byte[] Golden(string fileName) => File.ReadAllBytes(Path.Combine(goldenFolder, fileName));

    public static byte[] Invalid(string fileName) => File.ReadAllBytes(Path.Combine(invalidFolder, fileName));

    private static TheoryData<string> Names(string folder) {
        IEnumerable<string> names = Directory.GetFiles(folder, "*.json")
            .Select(Path.GetFileName)
            .OfType<string>()
            .Order(StringComparer.Ordinal);
        return new TheoryData<string>(names);
    }
}
