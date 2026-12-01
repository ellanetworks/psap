---
description: Receive emergency texts and AML from Ella SMSC.
---

# Connect to Ella SMSC

## 1. Prepare Ella SMSC

In Ella SMSC, follow [Route Emergency Texts](https://docs.ellanetworks.com/smsc/how_to/route_emergency_texts/): create an ESME, such as `tcc`, whose **Allowed networks** include Ella PSAP's address, and an emergency service, such as `text-to-911`, with `tcc` in its **ESMEs**. For AML, create a second ESME, such as `aml`, and an AML service with it. Note the passwords.

## 2. Add the SMSC

In Ella PSAP, go to **SMSCs** and click **Add SMSC**. Set:

- **Name**, such as `ella-smsc`.
- **Addresses**: the SMPP address of each Ella SMSC node, such as `10.90.3.5:2775`.
- **Texts system ID** and **Texts password**: the `tcc` ESME's.
- For AML, turn on **The SMSC sends AML**, and set **AML system ID** and **AML password**: the `aml` ESME's.

Click **Add**.

The SMSC's status turns **Bound** within a few seconds. In Ella SMSC, the **Emergency** page shows `tcc` and `aml` as bound.

The same can be done with the [SMSCs API](../reference/api/smscs.md).
