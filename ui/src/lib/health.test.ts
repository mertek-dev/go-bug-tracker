import { describe, expect, it } from "vitest";
import { crashFreeColor, formatPercent } from "./health";

describe("crashFreeColor", () => {
	it("is green at or above 99%", () => {
		expect(crashFreeColor(100)).toBe("text-success");
		expect(crashFreeColor(99)).toBe("text-success");
	});
	it("is amber between 95% and 99%", () => {
		expect(crashFreeColor(98.9)).toBe("text-warning");
		expect(crashFreeColor(95)).toBe("text-warning");
	});
	it("is red below 95%", () => {
		expect(crashFreeColor(94.99)).toBe("text-error");
		expect(crashFreeColor(0)).toBe("text-error");
	});
});

describe("formatPercent", () => {
	it("drops decimals for clean 100/0", () => {
		expect(formatPercent(100)).toBe("100%");
		expect(formatPercent(0)).toBe("0%");
	});
	it("rounds a near-100 value up to a clean 100", () => {
		expect(formatPercent(99.97)).toBe("100%");
	});
	it("keeps two decimals for partial values", () => {
		expect(formatPercent(99.42)).toBe("99.42%");
		expect(formatPercent(25)).toBe("25.00%");
	});
});
