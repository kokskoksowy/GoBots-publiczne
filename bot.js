const {
  Client,
  GatewayIntentBits,
  ActionRowBuilder,
  ButtonBuilder,
  ButtonStyle,
  ModalBuilder,
  TextInputBuilder,
  TextInputStyle,
} = require('discord.js');

const { spawn } = require('child_process');
const path = require('path');
require('dotenv').config();

const client = new Client({
  intents: [
    GatewayIntentBits.Guilds,
    GatewayIntentBits.GuildMessages,
  ],
});

const token = process.env.DISCORD_TOKEN;

const FIXED_BOT_COUNT = 50;
const FIXED_ATTACK_TIME_SEC = 60;

let runningProcess = null;
let currentOwnerId = null;
let currentTarget = null;
let attackEndTime = null;
let machineLock = false;

function buildButtons() {
  return new ActionRowBuilder().addComponents(
      new ButtonBuilder()
          .setCustomId('send_bots')
          .setLabel('Start')
          .setStyle(ButtonStyle.Success),

      new ButtonBuilder()
          .setCustomId('stop_bots')
          .setLabel('Stop')
          .setStyle(ButtonStyle.Danger),
  );
}

function isValidServerAddress(input) {
  if (!input) return false;

  const regex =
      /^(([a-zA-Z0-9_-]+\.)+[a-zA-Z]{2,}|((25[0-5]|2[0-4]\d|1\d\d|\d?\d)\.){3}(25[0-5]|2[0-4]\d|1\d\d|\d?\d))(:\d{1,5})?$/;

  return regex.test(input);
}

client.once('ready', async () => {
  console.log(`Zalogowano jako ${client.user.tag}`);

  const channel = await client.channels.fetch('1484567852576145638');

  await channel.send({
    content: 'maszynka do botowania serwerów minecraft kliknij Start wpisz ip i wbije 50 botów na wersji 1.21.11 narazie tylko ta jest wspierana',
    components: [buildButtons()],
  });
});

client.on('interactionCreate', async (interaction) => {
  try {

    /*
      START BUTTON
    */

    if (
        interaction.isButton() &&
        interaction.customId === 'send_bots'
    ) {

      if (runningProcess) {

        const remaining =
            Math.max(
                0,
                Math.ceil((attackEndTime - Date.now()) / 1000)
            );

        return interaction.reply({
          content:
              `maszynke używa <@${currentOwnerId}>\n` +
              `ip: ${currentTarget}\n` +
              `pozostało ${remaining} sekund`,
          flags: 64,
        });
      }

      const modal = new ModalBuilder()
          .setCustomId('send_bots_modal')
          .setTitle('Maszynka');

      const input = new TextInputBuilder()
          .setCustomId('server_ip')
          .setLabel('IP serwera')
          .setStyle(TextInputStyle.Short)
          .setRequired(true);

      modal.addComponents(
          new ActionRowBuilder().addComponents(input)
      );

      return interaction.showModal(modal);
    }

    /*
      MODAL
    */

    if (
        interaction.isModalSubmit() &&
        interaction.customId === 'send_bots_modal'
    ) {
      if (machineLock || runningProcess) {
        return interaction.reply({
          content: 'ktos już używa tej maszynki',
          ephemeral: true,
        });
      }

      machineLock = true;

      await interaction.deferReply({
        ephemeral: true,
      });

      const serverIp = interaction.fields
          .getTextInputValue('server_ip')
          .trim();

      if (!isValidServerAddress(serverIp)) {
        machineLock = false;
        return interaction.editReply({
          content: 'Niepoprawny adres IP.',
        });
      }

      const isWindows = process.platform === 'win32';

      const executableName = isWindows
          ? 'main.exe'
          : 'main-linux';

      const exePath = path.join(__dirname, executableName);

      try {

        const child = spawn(exePath, [
          '--address',
          serverIp,
          '--bots',
          String(FIXED_BOT_COUNT),
        ]);

        runningProcess = child;
        currentOwnerId = interaction.user.id;
        currentTarget = serverIp;
        machineLock = false;

        const logChannel = await client.channels.fetch('1404897836893601863');

        await logChannel.send(
            `<@${interaction.user.id}> odpalił maszynke na ip: ${serverIp}`
        );
        attackEndTime =
            Date.now() + (FIXED_ATTACK_TIME_SEC * 1000);

        child.stdout.on('data', (data) => {
          console.log(data.toString());
        });

        child.stderr.on('data', (data) => {
          console.log(data.toString());
        });

        child.on('close', () => {

          runningProcess = null;
          currentOwnerId = null;
          currentTarget = null;
          attackEndTime = null;
          machineLock = false;
        });

        child.on('error', async (err) => {

          console.error(err);

          runningProcess = null;
          currentOwnerId = null;
          currentTarget = null;
          attackEndTime = null;
          machineLock = false;

          try {
            await interaction.editReply({
              content: `Błąd uruchamiania: ${err.message}`,
            });
          } catch {}
        });

        setTimeout(() => {

          if (!runningProcess) return;

          try {
            runningProcess.kill('SIGKILL');
          } catch {}

        }, FIXED_ATTACK_TIME_SEC * 1000);

        return interaction.editReply({
          content:
              `uruchomiłeś maszynke\n` +
              `ip: ${serverIp}\n` +
              `czas: ${FIXED_ATTACK_TIME_SEC}s\n`+
          'boty powinny zacząć wbijać niestety wyłączyłem consolke bo jest zjebana',
        });

      } catch (err) {

        console.error(err);
        machineLock = false;

        return interaction.editReply({
          content: `błąd: ${err.message}`,
        });
      }
    }

    /*
      STOP BUTTON
    */

    if (
        interaction.isButton() &&
        interaction.customId === 'stop_bots'
    ) {

      if (!runningProcess) {
        return interaction.reply({
          content: 'maszynka nie jest aktualnie uruchamiana uruchom ją:)',
          ephemeral: true,
        });
      }

      if (interaction.user.id !== currentOwnerId) {

        const remaining =
            Math.max(
                0,
                Math.ceil((attackEndTime - Date.now()) / 1000)
            );

        return interaction.reply({
          content:
              `maszynke używa <@${currentOwnerId}> pozostało ${remaining} sekund`,
          ephemeral: true,
        });
      }

      try {

        runningProcess.kill('SIGKILL');

        runningProcess = null;
        currentOwnerId = null;
        currentTarget = null;
        attackEndTime = null;

        return interaction.reply({
          content: 'zatrzymałeś maszynke',
          ephemeral: true,
        });

      } catch (err) {

        console.error(err);

        return interaction.reply({
          content: 'nie udało się zatrzymać',
          ephemeral: true,
        });
      }
    }

  } catch (err) {

    console.error('interactionCreate ERROR');
    console.error(err);

    try {

      if (!interaction.replied && !interaction.deferred) {
        await interaction.reply({
          content: 'wystąpił błąd',
          ephemeral: true,
        });
      }

    } catch {}
  }
});

process.on('uncaughtException', (err) => {
  console.error('uncaughtException');
  console.error(err);
});

process.on('unhandledRejection', (err) => {
  console.error('unhandledRejection');
  console.error(err);
});

client.login(token);
