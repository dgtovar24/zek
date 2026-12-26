import { DORA, expect, secret, test, totp } from './zek';

const value = secret('valor-que-sobrevive-88');
const newPassword = secret('faro verde canta bajo 72');

test('segundo factor, passkey y recuperación con el kit', async ({ ana, open }) => {
  test.setTimeout(120_000);
  await ana.createProject('Cuenta');
  await ana.importEnv(`TOKEN=${value}\n`);
  const link = await ana.invite(DORA.username, ['Lectura en Development']);
  const dora = await open(DORA);
  const { page } = dora;
  const kit = await dora.accept(link);
  await ana.approve();

  await test.step('activar TOTP', async () => {
    await dora.link('Dora Vega dora').click();
    await dora.button('Activar 2FA').click();
    await dora.field('Contraseña maestra').fill(DORA.password);
    await dora.button('Continuar').click();
    const seed = await page.getByTestId('totp-secret').innerText();
    const code = totp(seed);
    await dora.field('Código de seis cifras').fill(code);
    await dora.button('Activar').click();
    const codes = (await page.getByLabel('Códigos de respaldo', { exact: true }).innerText()).trim().split(/\s+/);
    await dora.button('Ya los he guardado').click();
    await dora.logout();

    await dora.login();
    await dora.field('Código').fill(code); // un código usado no vale otra vez
    await dora.button('Verificar').click();
    await expect(page.getByRole('alert')).toContainText('ya se usó');
    await dora.field('Código').fill(totp(seed, 1));
    await dora.button('Verificar').click();
    await expect(dora.heading('Proyectos')).toBeVisible();
    await dora.link('Dora Vega dora').click();
    await dora.logout();

    await dora.login();
    await dora.field('Código').fill(codes[0] ?? '');
    await dora.button('Verificar').click();
    await expect(dora.heading('Proyectos')).toBeVisible();
  });

  await test.step('entrar y abrir la bóveda solo con una passkey', async () => {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', {
      options: { protocol: 'ctap2', ctap2Version: 'ctap2_1', transport: 'internal', hasResidentKey: true, hasUserVerification: true, hasPrf: true, isUserVerified: true, automaticPresenceSimulation: true },
    });
    await dora.link('Dora Vega dora').click();
    await dora.button('Registrar nueva passkey').click();
    await dora.field('Contraseña maestra').fill(DORA.password);
    await dora.dialog().getByLabel('Nombre').fill('Portátil');
    await dora.button('Continuar').click();
    await dora.closed();
    await expect(page.getByText('Portátil')).toBeVisible();
    await dora.logout();
    await dora.button('Iniciar sesión con passkey').click();
    await dora.link('Cuenta').click(); // sin pedir la contraseña
    await dora.expectValue('TOKEN', value);
    await page.reload();
    await dora.button('Desbloquear con passkey').click();
    await dora.expectValue('TOKEN', value);
  });

  await test.step('recuperar la cuenta con el Recovery Kit', async () => {
    await dora.link('Dora Vega dora').click();
    await dora.logout();
    await dora.link('¿Olvidaste la contraseña? Usa tu Recovery Kit').click();
    await expect(dora.heading('Recupera tu cuenta')).toBeVisible(); // /login también tiene un campo «Usuario»
    await dora.field('Usuario').fill(DORA.username);
    await dora.field('Clave de recuperación').fill(kit);
    await dora.field('Contraseña maestra nueva').fill(newPassword);
    await dora.field('Repite la contraseña').fill(newPassword);
    await dora.button('Descifrar y restablecer contraseña').click();
    expect(secret(await page.getByTestId('recovery-key').innerText())).not.toBe(kit);
    await page.getByRole('checkbox').check();
    await dora.button('Iniciar sesión').click();
    await dora.login(newPassword);
    await dora.field('Código').fill('AAAA-AAAA'); // el segundo factor sigue activo
    await dora.button('Verificar').click();
    await expect(page.getByRole('alert')).toBeVisible();
  });
});
