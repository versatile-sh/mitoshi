import type { HelpTab, PageHelp } from './pageHelp'

const saving = {
  name: 'Saving',
  text: 'A switch works at once. A number or a text waits for Save at the foot, and stays there while you look at another section.',
}

const signingIn = {
  name: 'Signing in',
  text: 'On your own machine there is no account and no password. When the server may act on GitHub, it opens your browser once with a link that works one time, and this browser stays signed in for 30 days. A sign-in page exists only when a company connects its own provider to a team server.',
}

/** What Help says on each tab of Alerting and on each section of Settings that is no page of its own. */
export const tabHelp: Record<HelpTab, PageHelp> = {
  'alerting-rules': {
    title: 'Rules',
    summary:
      'What makes Mitoshi say something about a run: your rules, the ones of extensions and the detectors that are built in.',
    panels: [
      {
        name: 'The list',
        text: 'Each has a switch and says how many of the last 30 finished runs it flags. What you click opens beside the list. A change is in force at once.',
      },
      {
        name: 'New rule',
        text: 'It flags a job or a step when all that you fill in holds. While you write, the form shows which of the last runs it would flag.',
      },
      {
        name: 'Detectors',
        text: 'What is built in, by what it looks at. Their numbers can be changed here too, with the same look at the last runs before you save.',
      },
    ],
  },
  'alerting-sinks': {
    title: 'Destinations',
    summary: 'The places that hear of a run, such as a channel in Slack or in Microsoft Teams.',
    panels: [
      {
        name: 'Connect Slack',
        text: 'Make an incoming webhook for the channel in Slack. Press New destination here, paste its address, choose what to hear of and save. On a team server you name the variable that holds the address.',
      },
      {
        name: 'Send a test message',
        text: 'It goes to the saved address, and the page says what came back.',
      },
      {
        name: 'The list',
        text: 'When each one sends, and what became of its last message. Of the address it shows the host only.',
      },
    ],
  },
  'alerting-lately': {
    title: 'Lately',
    summary: 'What the rules found, and what was sent.',
    panels: [
      {
        name: 'Rules that fired',
        text: 'The rules and detectors that flagged one of the last 30 finished runs. Each mark is a run, the newest at the right.',
      },
      {
        name: 'Messages sent',
        text: 'The last messages with the answer of the other side, or why one did not arrive. The list begins again when the server starts.',
      },
    ],
  },
  'settings-general': {
    title: 'Repositories',
    summary: 'The repositories this server reads from GitHub.',
    panels: [
      {
        name: 'Follow a repository',
        text: 'Type its owner and its name, or paste its address. The server checks that its token can read it, then reads its latest runs.',
      },
      {
        name: 'Followed',
        text: 'What you unfollow leaves every page, and Undo brings it back. What is followed through your token stays for as long as it can read it. A favourite gets a place in the menu.',
      },
      {
        name: 'Find a setting',
        text: 'Looks through all of Settings, also by what else people call a thing, and opens the row.',
      },
      signingIn,
    ],
  },
  'settings-display': {
    title: 'Display',
    summary: 'How Mitoshi looks in this browser. A change applies at once and stays in this browser.',
    panels: [
      {
        name: 'Appearance',
        text: 'Light, dark or as your computer is set, how close the rows stand, and whether the menu shows how much of the limit of GitHub is left.',
      },
      {
        name: 'Times and numbers',
        text: 'The time zone of every time and date, and how numbers and durations are written.',
      },
      {
        name: 'When a page opens',
        text: 'The time range and the refresh it starts with. A link that names its own keeps them.',
      },
    ],
  },
  'settings-data': {
    title: 'Server',
    summary: 'How this server reads GitHub, what it keeps and what its configuration file says.',
    panels: [
      {
        name: 'Reading GitHub',
        text: 'How often it asks while a run goes on and while nothing runs, and how many earlier runs the detectors compare with.',
      },
      {
        name: 'What is kept',
        text: 'Where the data is and how long it stays. Clear a cache when a page shows something older than GitHub.',
      },
      {
        name: 'Configuration file',
        text: 'When it was read, the line of a mistake, and what waits for a restart.',
      },
      saving,
      signingIn,
    ],
  },
  'settings-detectors': {
    title: 'Detectors',
    summary: 'What Mitoshi looks for in every run, and the numbers from which it speaks up.',
    panels: [
      { name: 'Switch', text: 'Turns a detector on or off for every repository.' },
      {
        name: 'Numbers',
        text: 'Each has a unit, the usual range and a default. An empty box goes back to the default.',
      },
      {
        name: 'The last runs',
        text: 'How many of the last 30 finished runs the detector flags, or would flag with what you typed, before you save it.',
      },
      saving,
    ],
  },
  'settings-cost': {
    title: 'CI prices',
    summary:
      'What one minute of each kind of machine (runner) costs. Every cost in Mitoshi comes from this table.',
    panels: [
      {
        name: 'Machines of GitHub',
        text: 'The price of a minute, and by how much GitHub multiplies the minutes of each kind of machine.',
      },
      {
        name: 'Your own machines',
        text: 'GitHub charges nothing for them. Put in what a minute costs you.',
      },
      {
        name: 'Where they come from',
        text: 'The list prices of GitHub with their date, a button that puts them back, and who saved the table before.',
      },
    ],
  },
  'settings-tokens': {
    title: 'Tokens',
    summary: 'The tokens this server uses and gives out. A value is never shown again.',
    panels: [
      {
        name: 'GitHub',
        text: 'Where the token comes from, what it may do, and how many requests are left this hour.',
      },
      {
        name: 'Sampler',
        text: 'The sampler is a small program that measures the machine while a job runs. With this token it may send the figures to this server. Replacing it writes a new one to the same file.',
      },
      {
        name: 'API tokens',
        text: 'For scripts and the command line, on a team server. A new one is shown once, when you create it.',
      },
    ],
  },
  'settings-orgs': {
    title: 'Organizations',
    summary: 'The GitHub organizations this server shows and reads.',
    panels: [
      {
        name: 'Follow',
        text: 'Every organization that the server finds, or only the ones you tick.',
      },
      {
        name: 'Organizations',
        text: 'Each with the number of its repositories. A change is in force at once: in the menu, on every page and in what the server asks GitHub for.',
      },
    ],
  },
  'settings-extensions': {
    title: 'Extensions',
    summary:
      'What was added to this server: a rule, a destination, a panel or a link, each from a folder of its own.',
    panels: [
      {
        name: 'Installed',
        text: 'Each with a switch, what it adds, what it did since the server started, and what is wrong with it.',
      },
      { name: 'Folder', text: 'Where the server looks for them. Read it now looks again at once.' },
      {
        name: 'Your own',
        text: 'Choose what it adds, then copy the command and the file to begin with. It works a few seconds after you save it.',
      },
    ],
  },
  'settings-ai': {
    title: 'Assistant',
    summary: 'Whether this organization may ask the assistant, with which model and what it may see.',
    panels: [
      {
        name: 'Two switches',
        text: 'The operator of the server turns the assistant on in the configuration, and an administrator allows it here. People can ask only with both.',
      },
      {
        name: 'What it may see',
        text: 'The kinds of data that go to the model with a question. It answers from the runs that the person who asks may already see.',
      },
      {
        name: 'Limits',
        text: 'What one person and the organization may spend in a day, and how long conversations are kept.',
      },
    ],
  },
}
