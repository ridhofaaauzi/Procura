export const approvalKeys = {
  all: ["approvals"] as const,
  inbox: () => [...approvalKeys.all, "inbox"] as const,
  inboxCount: () => [...approvalKeys.all, "inbox-count"] as const,
  // tugas milik saya pada satu PR (menentukan tombol Setujui/Tolak)
  task: (prId: string) => [...approvalKeys.all, "task", prId] as const,
};
