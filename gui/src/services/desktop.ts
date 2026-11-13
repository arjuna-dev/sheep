// Electron structured-clones its arguments. Vue proxies must never cross this
// boundary. Send small explicit DTOs, rather than reactive catalog objects.
const native = window.sheepDesktop;
const conversationRef = (conversation: SheepConversation): SheepConversation => ({ id: conversation.id, harness: conversation.harness });
const projectRef = (project: SheepProject): SheepProject => ({ name: project.name, path: project.path });

export const desktop: SheepDesktopAPI = {
  ...native,
  savePreferences: (input) => native.savePreferences({
    ...(input.boringUI !== undefined ? { boringUI: input.boringUI } : {}),
    ...(input.openAskTerminal !== undefined ? { openAskTerminal: input.openAskTerminal } : {}),
    ...(input.monthlyTokenTargets ? { monthlyTokenTargets: Object.fromEntries(Object.entries(input.monthlyTokenTargets)) } : {}),
  }),
  chatAction: ({ conversation, action, value }) => native.chatAction({ conversation: conversationRef(conversation), action, ...(value !== undefined ? { value } : {}) }),
  openChat: ({ conversation, harness }) => native.openChat({ conversation: conversationRef(conversation), ...(harness ? { harness } : {}) }),
  openProject: ({ project, harness, changeHarness }) => native.openProject({ project: projectRef(project), harness, ...(changeHarness !== undefined ? { changeHarness } : {}) }),
  openProjectFolder: ({ project }) => native.openProjectFolder({ project: projectRef(project) }),
  createProject: ({ name, harness }) => native.createProject({ name, harness }),
  projectAction: ({ project, action, value }) => native.projectAction({ project, action, ...(value !== undefined ? { value } : {}) }),
  createSchedule: (input) => native.createSchedule({ name: input.name, harness: input.harness, project: input.project, time: input.time, frequency: input.frequency, prompt: input.prompt, ...(input.weekday ? { weekday: input.weekday } : {}) }),
};
