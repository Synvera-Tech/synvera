import { expect, test } from "@playwright/test";

// Manual de Coluna 3ª ed. 2025, p.9: 3.07.15.02-4 is billed per segment, while 3.07.32.02-6
// (bone graft) is billed only once per surgery.
const PER_SEGMENT = "3.07.15.02-4";
const ONCE_PER_SURGERY = "3.07.32.02-6";

test("each code has its own quantity, editable only when the manual multiplies it", async ({ page }) => {
  await page.goto("/procedure?q=Artrodese%20cervical%20anterior");
  await page.getByText("ARTRODESE CERVICAL ANTERIOR", { exact: false }).first().click();

  const quantity = page.getByLabel(`Quantidade de ${PER_SEGMENT}`);
  await expect(quantity).toHaveValue("1");
  await expect(page.getByTestId(`fixed-qty-${ONCE_PER_SURGERY}`)).toBeVisible();
  await expect(page.getByLabel(`Quantidade de ${ONCE_PER_SURGERY}`)).toHaveCount(0);
  await expect(page.getByText("Quantidade do procedimento principal")).toHaveCount(0);

  const recalculated = page.waitForResponse(
    (r) =>
      r.url().includes("/api/calculate") &&
      (r.request().postDataJSON().selected_codes as { cbhpm_code: string; quantity_selected: number }[]).some(
        (c) => c.cbhpm_code === PER_SEGMENT && c.quantity_selected === 3,
      ),
  );
  await quantity.fill("3");
  const body = JSON.stringify(await (await recalculated).json());
  expect(body).toMatch(/"quantity_multiplier":3\b/);
});

// Manual SBN 2018 p.99: selective angiography is billed per vessel ("valor x4").
test("SBN per-vessel code is multiplied and the shared link reproduces the total", async ({ page, context }) => {
  const VESSEL = "4.08.12.04-9";
  await page.goto("/procedure?q=Angiografia%20cerebral%20de%204%20vasos");
  await page.getByText("ANGIOGRAFIA CEREBRAL DE 4 VASOS", { exact: false }).first().click();

  const quantity = page.getByLabel(`Quantidade de ${VESSEL}`);
  await expect(quantity).toHaveValue("1");
  await expect(page.locator(`label[for="code-qty-${VESSEL}"]`)).toHaveText("Vasos");
  await expect(page.getByText("Multiplicadores e Regras de Cobrança (Coluna)")).toHaveCount(0);

  const isTimesFour = (r: import("@playwright/test").Response) =>
    r.url().includes("/api/calculate") &&
    (r.request().postDataJSON().selected_codes as { cbhpm_code: string; quantity_selected: number }[]).some(
      (c) => c.cbhpm_code === VESSEL && c.quantity_selected === 4,
    );
  const recalculated = page.waitForResponse(isTimesFour);
  await quantity.fill("4");
  const response = await recalculated;
  const result = await response.json();
  const line = (b: typeof result) =>
    b.code_breakdown.find((c: { cbhpm_code: string }) => c.cbhpm_code === VESSEL);
  expect(line(result).quantity_multiplier).toBe(4);

  const payload = response.request().postDataJSON();
  const params = new URLSearchParams({
    sbn: payload.selected_procedure_ids.join(","),
    codes: payload.selected_codes.map((c: { cbhpm_code: string }) => c.cbhpm_code).join(","),
    an: payload.requires_anesthesia ? "1" : "0",
    route: payload.access_route_type,
    qty: `${VESSEL}:4`,
  });
  const shared = await context.newPage();
  const sharedCalculation = shared.waitForResponse(isTimesFour);
  await shared.goto(`/share?${params}`);
  const sharedResult = await (await sharedCalculation).json();
  expect(line(sharedResult).quantity_multiplier).toBe(4);
  expect(sharedResult.final_total).toBe(result.final_total);
});
