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
  await expect(quantity).toHaveValue("4");
  await expect(page.locator(`label[for="code-qty-${VESSEL}"]`)).toHaveText("Vasos");
  await expect(page.getByText("Multiplicadores e Regras de Cobrança (Coluna)")).toHaveCount(0);

  const isTimesThree = (r: import("@playwright/test").Response) =>
    r.url().includes("/api/calculate") &&
    (r.request().postDataJSON().selected_codes as { cbhpm_code: string; quantity_selected: number }[]).some(
      (c) => c.cbhpm_code === VESSEL && c.quantity_selected === 3,
    );
  const recalculated = page.waitForResponse(isTimesThree);
  await quantity.fill("3");
  const response = await recalculated;
  const result = await response.json();
  const line = (b: typeof result) =>
    b.code_breakdown.find((c: { cbhpm_code: string }) => c.cbhpm_code === VESSEL);
  expect(line(result).quantity_multiplier).toBe(3);

  const payload = response.request().postDataJSON();
  const params = new URLSearchParams({
    sbn: payload.selected_procedure_ids.join(","),
    codes: payload.selected_codes.map((c: { cbhpm_code: string }) => c.cbhpm_code).join(","),
    an: payload.requires_anesthesia ? "1" : "0",
    route: payload.access_route_type,
    qty: payload.selected_codes
      .map((c: { cbhpm_code: string; quantity_selected: number }) => `${c.cbhpm_code}:${c.quantity_selected}`)
      .join(";"),
  });
  const shared = await context.newPage();
  const sharedCalculation = shared.waitForResponse(isTimesThree);
  await shared.goto(`/share?${params}`);
  const sharedResult = await (await sharedCalculation).json();
  expect(line(sharedResult).quantity_multiplier).toBe(3);
  expect(sharedResult.final_total).toBe(result.final_total);
});

// CBHPM 2022 p.23 (4.3): the second side is billed at 50% through the same route.
test("bilateral craniotomy bills the second side at the access-route rate", async ({ page }) => {
  await page.goto("/procedure?q=Craniotomia%20descompressiva");
  await page.getByText("CRANIOTOMIA DESCOMPRESSIVA", { exact: false }).first().click();
  const recalculated = page.waitForResponse(
    (r) =>
      r.url().includes("/api/calculate") &&
      r.request().postDataJSON().selected_codes.some((c: { laterality: string }) => c.laterality === "BILATERAL"),
  );
  await page.getByRole("button", { name: /^Bilateral/ }).click();
  const response = await recalculated;
  const second = response.request().postDataJSON().access_route_type === "different" ? 1.7 : 1.5;
  const line = (await response.json()).code_breakdown.find(
    (c: { cbhpm_code: string }) => c.cbhpm_code === "3.02.15.02-1",
  );
  expect(line.laterality_multiplier).toBeCloseTo(second, 5);
});

// CBHPM 2022 p.215 cites at most 3 vessels, while the SBN manual bills x4: warn, never block.
test("angiography warns above the CBHPM vessel limit without blocking", async ({ page }) => {
  await page.goto("/procedure?q=Angiografia%20cerebral%20de%204%20vasos");
  await page.getByText("ANGIOGRAFIA CEREBRAL DE 4 VASOS", { exact: false }).first().click();
  const quantity = page.getByLabel("Quantidade de 4.08.12.04-9");
  const warning = page.locator('[id="code-qty-warning-4.08.12.04-9"]');
  await quantity.fill("3");
  await expect(warning).toHaveCount(0);
  await quantity.fill("4");
  await expect(warning).toContainText("máximo 3 vasos");
  await expect(warning).not.toContainText("Quantidade alta");
  await expect(quantity).toHaveValue("4");
});

test("high quantities ask for confirmation, from 8 in SBN and 17 in spine", async ({ page }) => {
  await page.goto("/procedure?q=Artrodese%20cervical%20anterior");
  await page.getByText("ARTRODESE CERVICAL ANTERIOR", { exact: false }).first().click();
  const quantity = page.getByLabel(`Quantidade de ${PER_SEGMENT}`);
  const warning = page.locator(`[id="code-qty-warning-${PER_SEGMENT}"]`);
  await quantity.fill("16");
  await expect(warning).toHaveCount(0);
  const recalculated = page.waitForResponse(
    (r) => r.url().includes("/api/calculate") && (r.request().postData() ?? "").includes('"quantity_selected":17'),
  );
  await quantity.fill("17");
  await expect(warning).toContainText("Quantidade alta");
  const line = (await (await recalculated).json()).code_breakdown.find(
    (c: { cbhpm_code: string }) => c.cbhpm_code === PER_SEGMENT,
  );
  expect(line.quantity_multiplier).toBe(17);

  await page.goto("/procedure?q=Angiografia%20cerebral%20de%204%20vasos");
  await page.getByText("ANGIOGRAFIA CEREBRAL DE 4 VASOS", { exact: false }).first().click();
  const dressing = page.getByLabel("Quantidade de 3.01.01.23-9");
  const dressingWarning = page.locator('[id="code-qty-warning-3.01.01.23-9"]');
  await dressing.fill("7");
  await expect(dressingWarning).toHaveCount(0);
  await dressing.fill("8");
  await expect(dressingWarning).toContainText("Quantidade alta");
});
