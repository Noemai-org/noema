package intake

// keepFreeze keeps the freeze row this reconciliation asks for, for the Recorder to write with whatever decision this evaluation records (RES-02, RES-04; REQ-RES-002, INV-20; A793, A794): a
// contradiction and a confirmed compensation each give one, any other classification none. An intent that names no target has nothing to freeze and can lead to no write (T14). A reconciliation that
// describes its evidence to the Record and freezes the target, but does not say on what basis, is an answer the step cannot use: the evaluation fails closed (INV-16), never without its row.
func (e *evaluation) keepFreeze(rec Reconciliation) error {
	if !rec.Classification.Freezes() || rec.FactStatus == "" || e.intent == nil || e.intent.TargetRef == "" {
		return nil
	}
	if rec.FreezeBasis == nil || rec.FreezeBasis.Result.Classification != rec.Classification {
		return errAnswer
	}
	set, err := rec.FreezeBasis.Freeze(e.intent.TenantID, e.intent.CorrelationID, e.intent.TargetRef)
	if err != nil {
		return err
	}
	e.freeze = &set
	return nil
}
