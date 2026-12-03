---
description: Receive emergency texts and AML from Ella SMSC.
---

# Connect to Ella SMSC

Receive emergency texts and AML from Ella SMSC.

## 1. Prepare Ella SMSC

In Ella SMSC:

- Go to **SMPP** and add an ESME for texts, such as `tcc`, with Ella PSAP's address in **Allowed networks**.
- Go to **Emergency** and add a service, such as `text-to-911`, with the numbers, such as `911`, and `tcc` in **ESMEs**.
- For AML, add a second ESME, such as `aml`, and a service with **AML** checked and `aml` in **ESMEs**.

## 2. Add the SMSC

In Ella PSAP, go to **Connections**, open the **SMSCs** tab, and click **Add**. Set:

- **Name**, such as `ella-smsc`.
- **Addresses**: the SMPP address of each Ella SMSC node, such as `10.90.3.5:2775`.
- **Texts system ID** and **Texts password**: the `tcc` ESME's.
- If Ella SMSC serves SMPP over TLS, turn on **TLS**.
- For AML, turn on **The SMSC sends AML**, and set **AML system ID** and **AML password**: the `aml` ESME's.

Click **Add**.

The SMSC's status turns **Bound** within a few seconds. In Ella SMSC, the **Emergency** page shows `tcc` and `aml` as bound.

The same can be done with the [SMSCs API](../reference/api/smscs.md).
