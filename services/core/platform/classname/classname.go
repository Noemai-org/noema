// Package classname reads a transaction classification name under either of its two spellings (DEBT-72, rulings A1067, A1099, A1544; AGENT-15; REQ-STM-002; INV-14).
//
// Four of the closed twelve classifications were renamed in enums.v3 (A1067). Old names stay as data: pack rule sets, trust limits, explanation templates and advice, every sealed snapshot
// and Record event already stored, and the merged contract context-snapshot.v1 carry them. This is the one table of the four renames, read by Trust and by the explanation code. It imports the
// generated contract types and the standard library only, and holds no pack identifier. Remove an entry only when no merged contract, pack or stored value carries the old name.
package classname

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// pair is one classification: its enums.v1 name (what a context-snapshot.v1 document lists) and its enums.v3 name (what a context-snapshot.v2 document lists). The unchanged eight have the same
// name in both.
type pair struct{ old, current string }

var table = []pair{
	{string(contracts.EnumsV1TransactionClassificationSUCCESSCONFIRMED), string(contracts.EnumsV3TransactionClassificationSUCCESSCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationREJECTEDCONFIRMED), string(contracts.EnumsV3TransactionClassificationREJECTEDCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED), string(contracts.EnumsV3TransactionClassificationORIGINAPPLIEDCOUNTERPARTUNCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), string(contracts.EnumsV3TransactionClassificationFINALITYPENDING)},
	{string(contracts.EnumsV1TransactionClassificationREVERSALPENDING), string(contracts.EnumsV3TransactionClassificationCOMPENSATIONPENDING)},
	{string(contracts.EnumsV1TransactionClassificationREVERSEDCONFIRMED), string(contracts.EnumsV3TransactionClassificationCOMPENSATIONCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationPOSSIBLEDUPLICATE), string(contracts.EnumsV3TransactionClassificationPOSSIBLEDUPLICATE)},
	{string(contracts.EnumsV1TransactionClassificationPARTIAL), string(contracts.EnumsV3TransactionClassificationPARTIAL)},
	{string(contracts.EnumsV1TransactionClassificationEXECUTIONOUTCOMEUNKNOWN), string(contracts.EnumsV3TransactionClassificationEXECUTIONOUTCOMEUNKNOWN)},
	{string(contracts.EnumsV1TransactionClassificationCONTRADICTORYSTATE), string(contracts.EnumsV3TransactionClassificationCONTRADICTORYSTATE)},
	{string(contracts.EnumsV1TransactionClassificationEVENTORDERUNCERTAIN), string(contracts.EnumsV3TransactionClassificationEVENTORDERUNCERTAIN)},
	{string(contracts.EnumsV1TransactionClassificationINSUFFICIENTEVIDENCE), string(contracts.EnumsV3TransactionClassificationINSUFFICIENTEVIDENCE)},
}

// Current returns the enums.v3 name for name, which may be the old name (enums.v1, enums.v2) or the new name of one of the four renamed classifications, or one of the unchanged eight. It
// returns "", false for anything else, so the set stays closed.
func Current(name string) (string, bool) {
	for _, p := range table {
		if name == p.old || name == p.current {
			return p.current, true
		}
	}
	return "", false
}

// Old returns the enums.v1 name for name, which must be a name of the twelve in either spelling: the spelling a context-snapshot.v1 document lists. It returns "", false for anything else.
func Old(name string) (string, bool) {
	for _, p := range table {
		if name == p.old || name == p.current {
			return p.old, true
		}
	}
	return "", false
}
