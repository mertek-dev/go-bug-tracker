import { describe, expect, it } from "vitest";
import {
	contextTitle,
	formatBytes,
	formatContextValue,
	humanizeKey,
	orderContextEntries,
} from "./contextformat";

describe("formatBytes", () => {
	it("scales to the right unit", () => {
		expect(formatBytes(0)).toBe("0 B");
		expect(formatBytes(512)).toBe("512 B");
		expect(formatBytes(1536)).toBe("1.5 KB");
		expect(formatBytes(8 * 1024 ** 3)).toBe("8.0 GB");
	});
});

describe("humanizeKey", () => {
	it("title-cases snake/kebab keys", () => {
		expect(humanizeKey("app_memory")).toBe("App Memory");
		expect(humanizeKey("processor_count")).toBe("Processor Count");
		expect(humanizeKey("boot-time")).toBe("Boot Time");
	});
});

describe("contextTitle", () => {
	it("maps known contexts and falls back", () => {
		expect(contextTitle("os")).toBe("Operating System");
		expect(contextTitle("device")).toBe("Device");
		expect(contextTitle("trace")).toBe("Trace details");
		expect(contextTitle("session")).toBe("Session");
		expect(contextTitle("custom_thing")).toBe("Custom Thing");
	});
});

describe("orderContextEntries", () => {
	it("puts high-signal contexts first, then alphabetical", () => {
		const entries: [string, number][] = [
			["zebra", 1],
			["os", 2],
			["trace", 3],
			["apple", 4],
			["runtime", 5],
		];
		expect(orderContextEntries(entries).map(([k]) => k)).toEqual([
			"trace",
			"runtime",
			"os",
			"apple",
			"zebra",
		]);
	});
});

describe("formatContextValue durations", () => {
	it("renders session-style duration seconds", () => {
		expect(formatContextValue("duration", 45)).toBe("45s");
		expect(formatContextValue("duration", 125)).toBe("2m 5s");
		expect(formatContextValue("duration", 3700)).toBe("1h 1m");
	});
});

describe("formatContextValue", () => {
	it("formats memory keys as bytes (number or numeric string)", () => {
		expect(formatContextValue("free_memory", 1024 ** 2)).toBe("1.0 MB");
		expect(formatContextValue("memory_size", "2147483648")).toBe("2.0 GB");
		expect(formatContextValue("app_memory", 52428800)).toBe("50.0 MB");
	});
	it("formats frequency, booleans, counts", () => {
		expect(formatContextValue("processor_frequency", 2400)).toBe("2,400 MHz");
		expect(formatContextValue("online", true)).toBe("Yes");
		expect(formatContextValue("processor_count", 8)).toBe("8");
	});
	it("passes plain strings and stringifies objects", () => {
		expect(formatContextValue("arch", "arm64")).toBe("arm64");
		expect(formatContextValue("misc", { a: 1 })).toBe('{"a":1}');
		expect(formatContextValue("name", null)).toBe("—");
	});
});
