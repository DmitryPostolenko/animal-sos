export type DeletionReceipt = {
  id: string;
  status: "requested";
  requested_at: string;
  cleanup_due_at: string;
  exception_codes: string[];
};

export const deletionStatuses = {
  requested: "Requested",
  processing: "Processing",
  completed: "Completed",
  failed: "Failed",
};

export type DeletionStatus = Omit<DeletionReceipt, "status"> & {
  status: keyof typeof deletionStatuses;
  completed_at: string | null;
};

export function DeletionDate({ value }: { value: string }) {
  return <time dateTime={value}>{new Date(value).toLocaleString()}</time>;
}

export function DeletionExceptions({ codes }: { codes: string[] }) {
  if (!codes.length) return null;
  return (
    <p>{codes.includes("lawful_preservation") ? "Legal requirements apply to some retained records." : "Some records are subject to mandatory retention."}</p>
  );
}
