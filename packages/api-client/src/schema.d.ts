// Generated from api/openapi.yaml by `task generate:web-client`. Do not edit.

export interface paths {
    "/v1/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The signed-in person
         * @description Who the session belongs to, with the household. On a host of its own, the API gives the web app the CSRF value in the response header X-CSRF-Token, which is empty without a session.
         */
        get: operations["getMe"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Create a household
         * @description A person is in at most one household.
         */
        post: operations["createHousehold"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/comparison": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Compare contributions and costs
         * @description Only members see signed contributions and costs for the selected month and all time in each currency. Shared repayments reduce both sides. Invalid months return invalid_request.
         */
        get: operations["compareHousehold"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A household
         * @description Only members see it.
         */
        get: operations["getHousehold"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * Rename a household
         * @description Every member may rename it.
         */
        patch: operations["updateHousehold"];
        trace?: never;
    };
    "/v1/households/{id}/people": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add someone without sign-in
         * @description A member can add a name without granting access. Returns invalid_request for an empty name or more than 100 entries.
         */
        post: operations["addHouseholdPerson"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/people/{person_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Edit a household entry
         * @description Replace the name, color and registered IBANs. Duplicate or invalid IBANs and stale revisions return invalid_request.
         */
        put: operations["updateHouseholdPerson"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/shares": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * Replace shares on shared accounts
         * @description Any member can replace allocations together. Include every member and household person once per account, including zero shares. Totals must equal 100 percent. Include the original shares for each account. If any split has changed, the server returns shares_changed and saves nothing. No account moves.
         */
        patch: operations["updateHouseholdShares"];
        trace?: never;
    };
    "/v1/households/{id}/people/{person_id}/remove": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Remove a household entry
         * @description Choose a replacement or leave each allocation unassigned. Stale or incomplete choices return invalid_request. The bookings stay.
         */
        post: operations["removeHouseholdPerson"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/leave": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Leave a household
         * @description Moves the accounts the person manages back to their personal space and removes their shares. The last member ends the household.
         */
        post: operations["leaveHousehold"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The invitations of a household
         * @description Newest first.
         */
        get: operations["listInvitations"];
        put?: never;
        /**
         * Invite a person
         * @description The answer is the same whether or not the address may sign in. No mail is sent. An invitation ends after 14 days.
         */
        post: operations["createInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/invitations/{invitation_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Withdraw an invitation
         * @description Only an open one.
         */
        delete: operations["withdrawInvitation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Invitations to the own address
         * @description Open ones only.
         */
        get: operations["listReceivedInvitations"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations/{id}/accept": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Accept an invitation
         * @description Joins the household.
         */
        post: operations["acceptInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations/{id}/decline": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Decline an invitation
         * @description The household sees it as declined.
         */
        post: operations["declineInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-applications": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own bank applications
         * @description With the redirect address to register.
         */
        get: operations["listBankApplications"];
        put?: never;
        /**
         * Add a bank application
         * @description Checks the pair with a request for the bank list, then stores the key encrypted.
         */
        post: operations["createBankApplication"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-applications/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a bank application
         * @description Refused while a connection uses it.
         */
        delete: operations["deleteBankApplication"];
        options?: never;
        head?: never;
        /**
         * Rename a bank application
         * @description Changes only the display name.
         */
        patch: operations["renameBankApplication"];
        trace?: never;
    };
    "/v1/bank-countries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List available bank countries
         * @description Lists countries with personal account access through your registered application, in country code order.
         */
        get: operations["listBankCountries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/banks": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The banks of a country
         * @description Needs an own application.
         */
        get: operations["listBanks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-logos/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The logo of a bank
         * @description For every signed-in person. The server fetches the logo from the bank provider when it has none or an old one, and answers 404 when no usable logo exists.
         */
        get: operations["getBankLogoContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own bank connections
         * @description They stay private also when an account is shared.
         */
        get: operations["listBankConnections"];
        put?: never;
        /**
         * Add a bank connection
         * @description The connection is pending until the consent is given.
         */
        post: operations["createBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a bank connection
         * @description Ends the consent at the provider. Accounts and transactions stay.
         */
        delete: operations["deleteBankConnection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}/authorize": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start the consent
         * @description Also renews an expired consent. The state is valid for 10 minutes.
         */
        post: operations["authorizeBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Read the bank now
         * @description Queue a manual read independently of unattended limits. See last_run for bank refusals. During a manual wait a repeat returns 429 with sync_limit_reached and the same UTC retry_at.
         */
        post: operations["syncBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own depot connections
         * @description They stay private also when an account is shared. Holds the redirect address to register at Parqet.
         */
        get: operations["listDepotConnections"];
        put?: never;
        /**
         * Add a depot connection
         * @description The connection is pending until the consent is given. A person has at most 10.
         */
        post: operations["createDepotConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A depot connection
         * @description A connection of another person answers 404.
         */
        get: operations["getDepotConnection"];
        put?: never;
        post?: never;
        /**
         * Remove a depot connection
         * @description Deletes the stored access and ends its links. Accounts keep the values of the past and take values by hand again. The person removes the integration at Parqet.
         */
        delete: operations["deleteDepotConnection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections/{id}/authorize": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start the consent at Parqet
         * @description Asks for the right to read portfolios only. Also renews a refused access. The state is valid for 10 minutes and works once.
         */
        post: operations["authorizeDepotConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections/{id}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Read Parqet now
         * @description Queues the daily read at once. It reads what Parqet holds and does not start a read of the broker. See last_attempt_at and error_code for its result.
         */
        post: operations["syncDepotConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections/{id}/portfolios": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The portfolios and their parts
         * @description Read from Parqet for this request. The securities of a portfolio are one part, and each cash holding is a part of its own. Cashflut never splits a sum. Cashflut links each part to its own account and keeps existing mappings.
         */
        get: operations["listDepotPortfolios"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-connections/{id}/links/{account_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Check an existing portfolio association
         * @deprecated
         * @description Pre-1.0 breaking change. Only repeating an existing link succeeds. New accounts are created on discovery. Use the account switch to suspend or resume an account.
         */
        put: operations["linkDepotAccount"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The accounts
         * @description The own accounts and those of the household.
         */
        get: operations["listAccounts"];
        put?: never;
        /**
         * Add a manual account
         * @description An account without a bank connection, in the personal space of the person.
         */
        post: operations["createAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/enabled": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Switch a connected account on or off
         * @description Only the owner can change a switch. Supply the parent connection ID. Omit it only to restore a disconnected account.
         */
        put: operations["setAccountEnabled"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * An account
         * @description An account of another person answers 404.
         */
        get: operations["getAccount"];
        put?: never;
        post?: never;
        /**
         * Delete an account
         * @description Deletes its balances and transactions. Refused while a bank connection reads it or a depot link gives its value.
         */
        delete: operations["deleteAccount"];
        options?: never;
        head?: never;
        /**
         * Edit an account name or kind
         * @description Only the manager can set either value or restore its latest bank default. Omitted fields keep their values. Cash and depots cannot have an IBAN. The institution cannot change while a bank connection reads the account.
         */
        patch: operations["updateAccount"];
        trace?: never;
    };
    "/v1/accounts/{id}/positions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The positions of a depot
         * @description The positions of the snapshot that the value of the account comes from, the largest first. Empty for an account whose value does not come from a depot.
         */
        get: operations["listAccountPositions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/assignment": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Assign an account or change its shares
         * @description The manager assigns an account to the household or takes it back. A member changes the shares of a household account.
         */
        put: operations["assignAccount"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/balance": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set the balance
         * @description The balance of an account as it is now. Only the person who manages it, else not_manager. An account with a bank connection takes a balance only in a currency whose state is missing, else account_connected. A balance the bank gives later takes its place. An account with a depot link takes none, else account_depot_linked. Without a connection, returns balance_conflict if another currency occupies the storage day. Returns invalid_request without a currency when the account does not hold exactly one, and for a currency other than those it holds. An account that holds none yet takes any.
         */
        put: operations["setAccountBalance"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/picture": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Upload a picture for an account
         * @description A PNG or JPEG file of at most 1 MiB and 2000 pixels per side, told from its content. It replaces the picture before it. Only the manager may, and only while no bank connection reads the account.
         */
        put: operations["uploadAccountPicture"];
        post?: never;
        /**
         * Remove the picture of an account
         * @description Only the manager may, also while a bank connection reads the account. An account without a picture answers 404.
         */
        delete: operations["deleteAccountPicture"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/account-pictures/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The picture of an account
         * @description For every person who sees the account.
         */
        get: operations["getAccountPictureContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/household-people/{id}/picture": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Upload a picture for a household entry
         * @description A PNG or JPEG file of at most 1 MiB and 2000 pixels per side, told from its content. It replaces the picture before it. Any household member may replace it.
         */
        put: operations["uploadHouseholdPersonPicture"];
        post?: never;
        /**
         * Remove the picture of a household entry
         * @description Any member may remove it. An entry without a picture answers 404.
         */
        delete: operations["deleteHouseholdPersonPicture"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/household-person-pictures/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The picture of a household entry
         * @description For every person who sees the entry.
         */
        get: operations["getHouseholdPersonPictureContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/interest-tax-settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get interest tax settings
         * @description Current members can read and replace the space estimate. Missing settings are off. Reads reset a previous year's remainder to the annual allowance.
         */
        get: operations["getInterestTaxSettings"];
        /**
         * Put interest tax settings
         * @description Current members can read and replace the space estimate. Missing settings are off. Reads reset a previous year's remainder to the annual allowance.
         */
        put: operations["putInterestTaxSettings"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/interest": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The interest terms of an account
         * @description Returns the stored interest terms for the current kind of the account, the rate in force today, the estimated interest of the running calendar year before tax and a calculated suggestion for savings accounts.
         */
        get: operations["getAccountInterest"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/interest-terms": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add an interest term
         * @description Adds an interest rate term to a savings account or fixed-term deposit with one currency. Only the person who manages the account.
         */
        post: operations["createInterestTerm"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/interest-terms/{term_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change an interest term
         * @description Replaces the fields of a stored interest term. Only the person who manages the account.
         */
        put: operations["updateInterestTerm"];
        post?: never;
        /**
         * Delete an interest term
         * @description Deletes a stored interest term. Only the person who manages the account.
         */
        delete: operations["deleteInterestTerm"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/import-preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview an import
         * @description What a CAMT.053 or CSV file would add. It stores nothing. Only the person who manages the account.
         */
        post: operations["previewImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/imports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The imports of an account
         * @description Newest first, without the undone ones. Only the person who manages the account.
         */
        get: operations["listImports"];
        put?: never;
        /**
         * Import a file
         * @description Stores the new rows of the file and the doubtful ones named in include. On a disconnected account, a closing balance that conflicts with another currency on the same day rejects the entire import with import_balance_conflict. Only the person who manages the account.
         */
        post: operations["createImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/imports/{import_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Undo an import
         * @description Removes the rows of the import. Rows that the bank has confirmed since stay as rows of the bank.
         */
        delete: operations["undoImport"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/open-purchases": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List purchases awaiting repayment
         * @description Only includes records visible to the signed-in person.
         */
        get: operations["listOpenPurchases"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-suggestions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List exact payment matches
         * @description Only includes records visible to the signed-in person.
         */
        get: operations["listRepaymentSuggestions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List recipient rules and payer switches
         * @description Only includes records visible to the signed-in person.
         */
        get: operations["listRepaymentSettings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-rules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Save or remove a recipient rule
         * @description Checks the current bookings and permissions of the selected space.
         */
        put: operations["setRepaymentRule"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-rules/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview a recipient rule
         * @description Checks the current bookings and permissions of the selected space.
         */
        post: operations["previewRepaymentRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-payers": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change automatic matching for a payer
         * @description Checks the current bookings and permissions of the selected space.
         */
        put: operations["setRepaymentPayer"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayment-suggestions/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm a proposed allocation
         * @description Checks the current bookings and permissions of the selected space.
         */
        post: operations["confirmRepayment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayments": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Split a payment between purchases
         * @description Saves all amounts together. A private split can only use your own share.
         */
        post: operations["allocateRepayment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/repayments/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Undo one repayment
         * @description Releases both amounts and prevents automatic matching of this pair.
         */
        delete: operations["undoRepayment"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/repayment-expectation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Mark a purchase for repayment
         * @description The payer helps find matching payments. A null payer clears the expectation and overrides rules.
         */
        put: operations["setRepaymentExpectation"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions
         * @description Newest first.
         */
        get: operations["listTransactions"];
        put?: never;
        /**
         * Enter a transaction
         * @description Only on an account without a bank connection, by the person who manages it.
         */
        post: operations["createTransaction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/pending-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The pending transactions
         * @description What the banks have announced and not booked, newest first. They count in no sum, and every sync replaces them.
         */
        get: operations["listPendingTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/pending-transactions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A pending transaction
         * @description Returns the current pending entry. A replaced entry or one outside your spaces returns 404.
         */
        get: operations["getPendingTransaction"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/recurrence": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Find recurring records for this booking
         * @description Find recurring records for this booking in the same space. Transfers and contributions are excluded.
         */
        get: operations["getPaymentOptions"];
        /**
         * Choose how a booking pays a recurring record
         * @description Choose how a booking pays a recurring record in the same space. Transfers and contributions are excluded. Switches may be at most 20 years ahead and count toward the history limits.
         */
        put: operations["setPaymentChoice"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recurring-payments/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List payments of a contract or recurring income
         * @description List payments of a contract or recurring income in the same space. Transfers and contributions are excluded.
         */
        get: operations["listRecurringPayments"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A transaction
         * @description A transaction of another person answers 404.
         */
        get: operations["getTransaction"];
        /**
         * Change a transaction
         * @description Only one that was entered by hand, by the person who manages the account.
         */
        put: operations["updateTransaction"];
        post?: never;
        /**
         * Delete a transaction
         * @description Only one that was entered by hand, by the person who manages the account.
         */
        delete: operations["deleteTransaction"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-review": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Categories to review
         * @description Returns categories with older bookings in your current spaces. The list is empty after you close the offer.
         */
        get: operations["getCategoryReview"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-review/acknowledge": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Dismiss the category review
         * @description Clears your offer on all devices. Repeating the request has no effect.
         */
        post: operations["acknowledgeCategoryReview"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/categories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The categories
         * @description The categories of the own spaces, by space, position, name and ID.
         */
        get: operations["listCategories"];
        put?: never;
        /**
         * Add a category
         * @description A main category needs a kind, a subcategory a parent. You can add a category when the space has fewer than 200.
         */
        post: operations["createCategory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/categories/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a category
         * @description Deletes its subcategories and the budgets of all of them too. A category in use needs a replacement of the same space, which the transactions and rules get.
         */
        delete: operations["deleteCategory"];
        options?: never;
        head?: never;
        /**
         * Rename a category
         * @description A null name gives a category of the starting set its translated name back.
         */
        patch: operations["updateCategory"];
        trace?: never;
    };
    "/v1/category-rules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The rules
         * @description In the order they apply: by space, priority, then the newest first.
         */
        get: operations["listCategoryRules"];
        put?: never;
        /**
         * Add a rule
         * @description Belongs to the space of its category and sorts that space again. A space holds at most 200.
         */
        post: operations["createCategoryRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-rules/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview a rule
         * @description What the conditions hit and what saving would change. Nothing is stored.
         */
        post: operations["previewCategoryRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-rules/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a rule
         * @description The category must be in the space of the rule.
         */
        put: operations["updateCategoryRule"];
        post?: never;
        /**
         * Delete a rule
         * @description Sorts the space again.
         */
        delete: operations["deleteCategoryRule"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/category": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set the category by hand
         * @description Null chooses Unsorted. No rule overwrites the value.
         */
        put: operations["setTransactionCategory"];
        post?: never;
        /**
         * Sort automatically again
         * @description Removes the value set by hand and sorts the space.
         */
        delete: operations["resetTransactionCategory"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/ai": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * What the model does for the signed-in person
         * @description Whether the installation has a model, how many tokens it used today and whether AI is on for the own spaces. The switches cover suggestions and questions, and the tokens of both count. It answers also while no model is set up.
         */
        get: operations["getAiStatus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/ai": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Switch AI for a space on or off
         * @description The switch allows suggestions and questions. Any member may change the switch of a household. Switching on answers ai_unavailable while no model is set up. Switching off removes the suggestions of the space. Switching on without every current confirmation returns ai_unconfirmed. Each question uses exactly one space.
         */
        put: operations["setAiEnabled"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/ai/model": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Save a model for one space
         * @description Replace a key or retain it for the same provider and endpoint. Saving turns sending off. A stale revision returns ai_changed. Policy refusals return ai_forbidden and exhausted budgets return ai_limit.
         */
        put: operations["saveAiModel"];
        post?: never;
        /**
         * Remove a saved model and key
         * @description Remove the saved credentials. A fallback needs fresh confirmation. A stale revision returns ai_changed. Policy refusals return ai_forbidden and exhausted budgets return ai_limit.
         */
        delete: operations["removeAiModel"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/ai/model/test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Test an unsaved model
         * @description Send only synthetic data. Only the supplier may reuse the saved key. No settings change. A stale revision returns ai_changed. Policy refusals return ai_forbidden and exhausted budgets return ai_limit.
         */
        post: operations["testAiModel"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/ai/confirmation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Confirm the current disclosure
         * @description Confirm for the signed-in member only. Sending waits for every current member. A stale revision returns ai_changed. Policy refusals return ai_forbidden and exhausted budgets return ai_limit.
         */
        put: operations["confirmAiModel"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/sorting": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Review sorting
         * @description Read totals and a page of groups or runs. Supply a reference to list its transactions. Keep the original since and through values while paging.
         */
        get: operations["getSorting"];
        put?: never;
        /**
         * Review a sorting group
         * @description Acknowledge a visit, assign a group or decide on a proposal. A changed group returns preview_changed.
         */
        post: operations["reviewSorting"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/sorting/undo": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Undo automatic sorting
         * @description Supply the reviewed version to undo all active assignments in a run. A changed run returns 409. Supply a transaction ID instead for single undo.
         */
        post: operations["undoSorting"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/category-suggestion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Dismiss a suggestion
         * @description Removes the suggested category. The model is not asked for this transaction again. To accept a suggestion, set the category.
         */
        delete: operations["dismissCategorySuggestion"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/account-arrangements": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read personal account arrangements
         * @description Read personal account arrangements.
         */
        get: operations["getAccountArrangements"];
        /**
         * Replace personal account arrangements
         * @description Save the complete layout with the current revision in at most 1 MiB. A stale revision returns 409. Names must be trimmed and nonempty. Each visible account and kind bucket may occur once per arrangement. IDs must be unique among siblings.
         */
        put: operations["setAccountArrangements"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/household-counting": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read how the household counts in personal reports
         * @description The choice belongs to the signed-in person. Without a choice, personal reports use shares.
         */
        get: operations["getHouseholdCounting"];
        /**
         * Set how the household counts in personal reports
         * @description Only the signed-in person’s reports use this choice.
         */
        put: operations["setHouseholdCounting"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/overview-settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read personal account choices and horizon
         * @description Read personal account choices and horizon.
         */
        get: operations["getOverviewSettings"];
        /**
         * Replace personal account choices and horizon
         * @description Replace personal account choices and horizon.
         */
        put: operations["setOverviewSettings"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recurring": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Group active costs and income after filtering
         * @description Group active costs and income after filtering.
         */
        get: operations["getRecurring"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/recurring": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download the same filtered rows as UTF-8 CSV
         * @description Download the same filtered rows as UTF-8 CSV.
         */
        get: operations["exportRecurring"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recurring-incomes": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add or confirm a recurring receipt
         * @description Add or confirm a recurring receipt.
         */
        post: operations["createIncome"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recurring-incomes/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Correct a saved receipt on the same account
         * @description Omit bounds to keep them or send an empty string to clear a bound. Dates must be ordered. Supply at most one positive amount per effective day.
         */
        put: operations["updateIncome"];
        post?: never;
        /**
         * Delete a saved receipt and release its estimate
         * @description Delete a saved receipt and release its estimate.
         */
        delete: operations["deleteIncome"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/income-suggestions/{id}/dismiss": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Dismiss the series of a detected receipt
         * @description Dismiss the series of a detected receipt.
         */
        post: operations["dismissIncome"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/income-rejections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Allow a dismissed series to appear again
         * @description Allow a dismissed series to appear again.
         */
        delete: operations["restoreIncome"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/overview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Monthly bookings and available money
         * @description monthly holds the bookings of the month and, with period, what is left until the end of the period. currencies holds the available money: personal balances by currency through the inclusive UTC cutoff. There an unknown source excludes the account and its payments, and other unavailable balances withhold the currency total. Report filters leave the available money, its cutoff and the alerts unchanged.
         */
        get: operations["getOverview"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contracts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The contracts
         * @description The contracts of the own spaces, ended ones included, oldest first. The amount and the next due date are followed from the transactions on each read.
         */
        get: operations["listContracts"];
        put?: never;
        /**
         * Add a contract
         * @description By hand, or to confirm a suggestion with its values. A space holds at most 200.
         */
        post: operations["createContract"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contracts/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a contract
         * @description Replaces the values. The payments are followed from the new due date.
         */
        put: operations["updateContract"];
        post?: never;
        /**
         * Delete a contract
         * @description For a contract that was added by mistake. Its documents are deleted with it. Its payments can be suggested again.
         */
        delete: operations["deleteContract"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contracts/{id}/documents": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The documents of a contract
         * @description Oldest first. Every person who sees the contract sees its documents.
         */
        get: operations["listContractDocuments"];
        put?: never;
        /**
         * Add a document to a contract
         * @description A PDF, JPEG or PNG file of at most 10 MiB, told from its content. A contract has at most 20 documents.
         */
        post: operations["uploadContractDocument"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-documents/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a document
         * @description The contract stays.
         */
        delete: operations["deleteContractDocument"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-documents/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download a document
         * @description The file as it was uploaded.
         */
        get: operations["getContractDocumentContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-document-counts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Documents that go with a deletion
         * @description How many contract documents go with a contract, an account or, without a parameter, the own account at Cashflut. At most one parameter.
         */
        get: operations["countContractDocuments"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-suggestions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Suggested contracts
         * @description Recurring payments of the last three years that are no contract and were not rejected.
         */
        get: operations["listContractSuggestions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-suggestions/{id}/reject": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reject a suggestion
         * @description The payments are not suggested again until the rejection is removed. 404 when the suggestion is no longer offered.
         */
        post: operations["rejectContractSuggestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-rejections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Rejected suggestions
         * @description The rejected suggestions of the own spaces, oldest first.
         */
        get: operations["listContractRejections"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-rejections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Bring a suggestion back
         * @description Removes the rejection, so the payments can be suggested again.
         */
        delete: operations["deleteContractRejection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-summary": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Fixed costs and expected payments
         * @description The fixed costs per month and year and the payments expected until the end of the month, per currency. Ended contracts and suggestions do not count. 404 for household without one.
         */
        get: operations["getContractSummary"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/goals": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The savings goals
         * @description The goals of the own spaces, those of the personal space first, then by date. What is saved is read from the linked account or the amount entered by hand.
         */
        get: operations["listGoals"];
        put?: never;
        /**
         * Add a savings goal
         * @description Saved is the balance of one account or an amount entered by hand, so exactly one of account_id and saved is set. An account serves one goal of a space. A space holds at most 100.
         */
        post: operations["createGoal"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/goals/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a savings goal
         * @description Replaces all values except the space and the currency.
         */
        put: operations["updateGoal"];
        post?: never;
        /**
         * Delete a savings goal
         * @description The linked account does not change.
         */
        delete: operations["deleteGoal"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The projects
         * @description The projects of the own spaces, those of the personal space first, open before closed, then the newest. What a project costs is added up on each read, per currency.
         */
        get: operations["listProjects"];
        put?: never;
        /**
         * Add a project
         * @description A project belongs to the personal space or to the household and groups transactions. It changes no category and no budget. A space holds at most 100, open and closed together.
         */
        post: operations["createProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A project
         * @description The project with what it costs per currency and category.
         */
        get: operations["getProject"];
        /**
         * Change a project
         * @description Replaces all values except the space. A closed project is refused.
         */
        put: operations["updateProject"];
        post?: never;
        /**
         * Delete a project
         * @description Its transactions stay.
         */
        delete: operations["deleteProject"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/close": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Close a project
         * @description A closed project takes no change of its values and transactions until it is reopened. Closing a closed one changes nothing.
         */
        post: operations["closeProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/reopen": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reopen a project
         * @description Reopening an open project changes nothing.
         */
        post: operations["reopenProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions of a project
         * @description Newest first, each with what it counts.
         */
        get: operations["listProjectTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/transactions/{transaction_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Add a transaction to a project
         * @description A transaction is in at most one project of a space: from another project of the same space it moves here. A project of the household takes only transactions of household accounts.
         */
        put: operations["addProjectTransaction"];
        post?: never;
        /**
         * Take a transaction out of a project
         * @description The transaction stays.
         */
        delete: operations["removeProjectTransaction"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/add-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add several transactions to a project
         * @description Adds at most 100 transactions in one step, as adding one does. A transaction that cannot be added is skipped and counted with the reason, the others are added.
         */
        post: operations["addSelectionToProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/remove-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Take several transactions out of a project
         * @description Takes at most 100 transactions out in one step. A transaction that is not in the project is skipped and counted with the reason.
         */
        post: operations["removeSelectionFromProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/forecast": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The forecast of the liquid money
         * @description Per currency the balance of the current, savings, cash and card accounts, an estimate of it for the end of this month and of the 12 months after it with a range, and whether what is usually left is enough for the savings goals. It needs 3 full months of transactions. 404 for household without one.
         */
        get: operations["getForecast"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The accounts as CSV
         * @description The accounts the person manages.
         */
        get: operations["exportAccounts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions as CSV
         * @description Every transaction of the accounts the person manages.
         */
        get: operations["exportTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/data": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own data as JSON
         * @description The person, the bank access, the managed accounts with their rows and the own shares. No key and no session.
         */
        get: operations["exportData"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-kinds": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own kinds of tax marks
         * @description The kinds the person added, by name. The fixed ones are the values of TaxKindKey.
         */
        get: operations["listTaxKinds"];
        put?: never;
        /**
         * Add a kind
         * @description A person has at most 50 own kinds.
         */
        post: operations["createTaxKind"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-kinds/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a kind
         * @description Refused with tax_kind_in_use while a mark has it.
         */
        delete: operations["deleteTaxKind"];
        options?: never;
        head?: never;
        /**
         * Rename a kind
         * @description The marks of the kind keep it.
         */
        patch: operations["updateTaxKind"];
        trace?: never;
    };
    "/v1/tax-years": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The years with tax marks
         * @description The years with own marks, newest first.
         */
        get: operations["listTaxYears"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-marks": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The tax marks of a year
         * @description The own marks, the newest booking first. Nobody else sees them.
         */
        get: operations["listTaxMarks"];
        put?: never;
        /**
         * Mark a transaction for the tax return
         * @description Only a booked transaction the person sees. Refused with tax_mark_exists when the person has marked it.
         */
        post: operations["createTaxMark"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-marks/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A tax mark
         * @description Works also after the person lost sight of the transaction.
         */
        get: operations["getTaxMark"];
        put?: never;
        post?: never;
        /**
         * Remove a tax mark
         * @description Its receipts are deleted with it.
         */
        delete: operations["deleteTaxMark"];
        options?: never;
        head?: never;
        /**
         * Change a tax mark
         * @description Sets the kind, the note and the year. Works also after the person lost sight of the transaction.
         */
        patch: operations["updateTaxMark"];
        trace?: never;
    };
    "/v1/tax-marks/{id}/receipts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Attach a receipt
         * @description A PDF, JPEG or PNG file of at most 10 MiB, told from its content. A mark has at most 20 receipts.
         */
        post: operations["uploadTaxReceipt"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-receipts/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a receipt
         * @description The mark stays.
         */
        delete: operations["deleteTaxReceipt"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-receipts/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download a receipt
         * @description The file as it was uploaded.
         */
        get: operations["getTaxReceiptContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tax-mark-counts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * What goes with a deletion
         * @description How many marks and receipts of everybody go with an account, an import, a transaction entered by hand or, without a parameter, the own account at Cashflut. At most one parameter. It does not say whose they are.
         */
        get: operations["countTaxMarks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/file-storage": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Whether files can be stored
         * @description Without a file store the app offers no files.
         */
        get: operations["getFileStorage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/tax-years/{year}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The tax marks of a year as ZIP
         * @description A CSV file of the own marks and their receipts.
         */
        get: operations["exportTaxYear"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * How to subscribe to notifications
         * @description The public VAPID key of this installation, or null while it sends no notifications.
         */
        get: operations["getPushConfig"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Switch notifications on for a device
         * @description Stores the subscription of a browser. The same endpoint of the same person again updates it. A person keeps the newest 20 devices. It answers invalid_request while the installation sends no notifications, or with keys that do not decode.
         */
        post: operations["createPushSubscription"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Switch notifications off for a device
         * @description Removes a subscription of the signed-in person.
         */
        delete: operations["deletePushSubscription"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * What a person hears about
         * @description The switches and the amount of the signed-in person. They hold on all devices. A person who never changed them gets every kind and the amount 0.
         */
        get: operations["getPushSettings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * Change what a person hears about
         * @description Changes the given fields and leaves the others. It works while the installation sends no notifications.
         */
        patch: operations["updatePushSettings"];
        trace?: never;
    };
    "/v1/auth/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Finish the sign-in
         * @description The redirect address of the OpenID provider. It keeps the answer for five minutes at most and opens a page of the web app, which redeems it once with takeOIDCResult.
         */
        get: operations["finishSignIn"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/profile": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read your profile
         * @description Use the full email when unnamed and render initials locally when there is no picture.
         */
        get: operations["getProfile"];
        /**
         * Set or clear your name
         * @description Supply display_name. Null clears it. Reject controls and trim outer whitespace before counting 1 to 100 code points.
         */
        put: operations["setDisplayName"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/profile/picture": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Replace your picture
         * @description Send raw JPEG, PNG or static WebP up to 5 MiB, 8192 per side and 16 million pixels. JPEG files may contain up to 32 scans. Store a centered 256 by 256 JPEG up to 256 KiB.
         */
        put: operations["putPicture"];
        post?: never;
        /**
         * Remove your picture
         * @description Clear the picture and retire its URL.
         */
        delete: operations["deletePicture"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/{account_id}/pictures/{picture_version}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read a profile picture
         * @description Use this mount-relative URL with the current version. Check permission even for cached pictures. Return 404 for denied, absent or stale pictures.
         */
        get: operations["getPicture"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sign-in-methods": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Show available sign-in methods
         * @description Ignore credentials. List usable providers by ID. Password signup requires both password and signup.
         */
        get: operations["signInMethods"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/sign-in-methods": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Inspect your sign-in methods
         * @description Page through linked identities in attachment order. Removal still requires fresh authentication.
         */
        get: operations["accountSignInMethods"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/deletion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Request account deletion
         * @description Supply the current password or a deletion challenge and any required second factor.
         */
        post: operations["authDeleteAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/deletion/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a passkey assertion for deletion
         * @description Pass publicKey to navigator.credentials.get.
         */
        post: operations["beginDeletionPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/deletion/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Verify a passkey for deletion
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishDeletionPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/deletion/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reauthenticate for deletion
         * @description Choose a linked provider and navigate to the returned authorization URL.
         *     In direct mode the callback returns 202 with a challenge for DeleteAccount.
         *     In redirect mode the callback returns 303. POST /v1/oidc/results returns 202 with the challenge.
         */
        post: operations["startDeletionOIDC"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/credential-changes/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a passkey assertion for a credential change
         * @description Pass publicKey to navigator.credentials.get.
         */
        post: operations["beginCredentialPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/credential-changes/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Verify a passkey for a credential change
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishCredentialPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/credential-changes/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reauthenticate for a credential change
         * @description Choose a linked provider and navigate to the returned authorization URL.
         *     In direct mode the callback returns 202 with a challenge for the chosen operation.
         *     In redirect mode the callback returns 303. POST /v1/oidc/results returns 202 with the challenge.
         */
        post: operations["startCredentialOIDC"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/totp/recovery-codes": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Replace recovery codes
         * @description Replace all codes for an active enrollment.
         */
        post: operations["regenerateRecoveryCodes"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/oidc/unlink": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Unlink a provider identity
         * @description Keep at least one usable sign-in method. Missing or invalid tenant selectors return 400.
         */
        post: operations["unlinkOIDC"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign in
         * @description Enrolled accounts must complete a challenge before receiving cookies. Return 403 if password login is disabled.
         */
        post: operations["login"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions/current": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the current account
         * @description Return only ID and email.
         */
        get: operations["currentAccount"];
        put?: never;
        post?: never;
        /**
         * Sign out
         * @description Revoke this session and clear both cookies. A successful response is empty.
         */
        delete: operations["logout"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Replace the password
         * @description Set or change the password and revoke every session. Success has no body.
         */
        post: operations["changePassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions/complete": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Complete sign-in
         * @description Spend one proof and the challenge together. A disabled password login returns 403 even for a pending challenge.
         */
        post: operations["completeLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/totp-enrollments": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start TOTP setup
         * @description Replace pending setup. Keep any active factor until confirmation.
         */
        post: operations["beginTOTP"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/totp-enrollments/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm TOTP setup
         * @description Spend the first step and revoke other sessions.
         */
        post: operations["confirmTOTP"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/totp/disable": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Turn off TOTP
         * @description Retire the current factor.
         */
        post: operations["disableTOTP"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/passkeys/registration/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start passkey registration
         * @description Require a resident key and user verification. Pass publicKey to navigator.credentials.create.
         */
        post: operations["beginRegistration"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/passkeys/registration/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Register a passkey
         * @description Send the browser credential JSON in the same session. Duplicate IDs return 409.
         */
        post: operations["finishRegistration"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start discoverable sign-in
         * @description Pass publicKey to navigator.credentials.get without choosing an account.
         */
        post: operations["beginPasskeyLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign in with a passkey
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishPasskeyLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/passkeys": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List your passkeys
         * @description Return IDs and creation times in raw credential ID order. Omit cursor for the first page.
         */
        get: operations["listPasskeys"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/passkeys/{credentialId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a passkey
         * @description Keep at least one sign-in method. Removing the last returns 409.
         */
        delete: operations["removePasskey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/sessions/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start provider sign-in
         * @description Choose a configured provider. Navigate to the returned authorization URL.
         */
        post: operations["startOIDC"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/accounts/current/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Link a provider to this session
         * @description Choose a configured provider. Navigate to the returned authorization URL.
         */
        post: operations["startOIDCLink"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/v1/oidc/results": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Redeem a provider result once
         * @description Send the attempt ID only in JSON (4096 bytes maximum) with the exact app Origin
         *     and current browser proof. Link and confirmation require the original session
         *     and CSRF cookie and header. Redeem before the earlier of five minutes from
         *     start and one minute from verification. A 403 oidc_refused means access denied,
         *     502 oidc_failed means provider failure and 410 oidc_stale means unavailable or spent.
         */
        post: operations["takeOIDCResult"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Return from the bank
         * @description The redirect address of the bank application. It needs the session of the person who started the consent, and redirects to the page Bank access. Without a session it redirects to sign-in.
         */
        get: operations["finishBankConsent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/depot-callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Return from Parqet
         * @description The redirect address to register at Parqet. It needs the session of the person who started the consent, and redirects to the page Bank access without the code and the state. Without a session it redirects to sign-in.
         */
        get: operations["finishDepotConsent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Changes as server-sent events
         * @description Sends the event `accounts` when accounts, transactions, categories, rules, connections or the household of the person changed.
         */
        get: operations["streamEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recipients/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Show a recipient from a booking over up to 120 months
         * @description Show a recipient from a booking over up to 120 months. Groups belong only to the signed-in person. Aliases require a visible booking.
         */
        get: operations["getRecipient"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recipient-groups": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List personal groups and their visible aliases
         * @description List personal groups and their visible aliases. Groups belong only to the signed-in person. Aliases require a visible booking. A full statistics queue returns 429 with rate_limited.
         */
        get: operations["listRecipientGroups"];
        put?: never;
        /**
         * Group names and IBANs from bookings
         * @description Each person can keep 100 groups and 200 aliases across all groups. Exceeding either limit returns 409 with limit_reached. Aliases require a visible booking. A full statistics queue returns 429 with rate_limited.
         */
        post: operations["createRecipientGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/recipient-groups/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Rename a group and add or remove selected aliases
         * @description Each person can keep 200 aliases across all groups, including hidden aliases. Exceeding this limit after removals returns 409 with limit_reached. Aliases require a visible booking. A full statistics queue returns 429 with rate_limited.
         */
        put: operations["updateRecipientGroup"];
        post?: never;
        /**
         * Ungroup all names and IBANs
         * @description Ungroup all names and IBANs. Groups belong only to the signed-in person. Aliases require a visible booking.
         */
        delete: operations["deleteRecipientGroup"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/statistics": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The statistics of a month
         * @description Income, spending, categories, counterparties and balances of the chosen month or period and the 12 before it, per currency. The view person has the own accounts in full and the own share of household accounts, household the accounts of the household in full.
         */
        get: operations["getStatistics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/net-worth": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The net worth over 13 months
         * @description What is owned and owed at the end of the chosen month and of the 12 before it, today for the running month, per currency. Nothing is converted. The view person has the own accounts in full and the own share of household accounts, household the accounts of the household in full. A loan always counts as a minus.
         */
        get: operations["getNetWorth"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/statistics/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions behind a figure
         * @description Newest first, each with what it counts in the view.
         */
        get: operations["listStatisticsTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/budgets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List budgets
         * @description The budgets of the own spaces, or of one of them, with what is spent in the running month or year. Those of the person come first.
         */
        get: operations["listBudgets"];
        put?: never;
        /**
         * Add a budget
         * @description Belongs to the space of its category, which is a spending category. A category has one budget per period and currency. A space holds at most 100.
         */
        post: operations["createBudget"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/budgets/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a budget
         * @description The limit applies to the running period and the later ones. Category, period and currency stay.
         */
        put: operations["updateBudget"];
        post?: never;
        /**
         * Delete a budget
         * @description Removes the budget with all its limits.
         */
        delete: operations["deleteBudget"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own conversations
         * @description Newest first.
         */
        get: operations["listConversations"];
        put?: never;
        /**
         * Ask a question in a new conversation
         * @description Stores the question and answers it in the background with the model of the operator. The live events tell when it is done. Needs the AI switch of the personal area. Accounts of the household are read only while the switch of the household is on.
         */
        post: operations["createConversation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A conversation
         * @description With all its questions, oldest first.
         */
        get: operations["getConversation"];
        put?: never;
        post?: never;
        /**
         * Delete a conversation
         * @description With all its questions and answers, for good.
         */
        delete: operations["deleteConversation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}/questions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Ask a further question
         * @description In an existing conversation. The model also gets the last five questions of the conversation and the queries they ran, not their answers.
         */
        post: operations["askQuestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @description Clients branch on code. Detail is for display. */
        AuthProblem: {
            /** @example 401 */
            status: number;
            /**
             * @example unauthorized
             * @enum {string}
             */
            code: "invalid" | "unauthorized" | "forbidden" | "fresh_authentication_required" | "missing" | "method" | "conflict" | "large" | "media" | "limited" | "internal" | "oidc_stale" | "oidc_failed" | "oidc_refused";
            /** @example Authentication required. */
            detail: string;
        };
        AuthProfile: {
            /** Format: uuid */
            account_id: string;
            email: string;
            display_name: string | null;
            /** Format: uuid */
            picture_version: string | null;
        };
        AuthOfferedMethods: {
            /** @example true */
            password: boolean;
            /** @example true */
            passkey: boolean;
            /**
             * @example open
             * @enum {string}
             */
            signup_mode: "open" | "invitation_only" | "closed";
            /** @example false */
            signup: boolean;
            /** @example false */
            email_sign_in: boolean;
            /** @example false */
            password_reset: boolean;
            providers: components["schemas"]["AuthSignInProvider"][];
        };
        AuthSignInProvider: {
            /** @example work */
            id: string;
            /** @example Work */
            display_name: string;
        };
        AuthAccountMethods: {
            /** @example true */
            password_set: boolean;
            /** @example false */
            totp_enabled: boolean;
            /**
             * Format: int64
             * @example 0
             */
            recovery_codes_remaining: number;
            identities: {
                items: components["schemas"]["AuthLinkedIdentity"][];
                /** @example  */
                next_cursor: string;
            };
        };
        AuthLinkedIdentity: {
            provider: components["schemas"]["AuthSignInProvider"] | null;
            /**
             * @description Concrete issuer for Microsoft aliases. Required with the exact subject when unlinking an alias.
             * @example https://login.microsoftonline.com/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/v2.0
             */
            issuer?: string;
            /**
             * @description Supply this exact value and the configured provider ID to unlink.
             * @example person
             */
            subject: string;
            /** @example person@example.com */
            email: string | null;
            /**
             * Format: date-time
             * @example 2026-01-01T00:00:00Z
             */
            linked_at: string;
            /** @example true */
            removable: boolean;
        };
        /**
         * @description Use one first factor and at most one code.
         * @example {
         *       "current_password": "synthetic example"
         *     }
         */
        AuthDeletionProof: {
            challenge?: components["schemas"]["AuthChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /**
         * @description Opaque proof bound to the first credential and operation.
         * @example AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
         */
        AuthChallengeValue: string;
        /**
         * @description Six decimal digits from an authenticator.
         * @example 123456
         */
        AuthAuthenticatorCode: string;
        /**
         * @description Discoverable sign-in has no allowCredentials list.
         * @example {
         *       "publicKey": {
         *         "challenge": "AQID",
         *         "rpId": "example.org",
         *         "userVerification": "preferred"
         *       }
         *     }
         */
        AuthRequestOptions: {
            /** @description WebAuthn options with binary fields encoded as unpadded base64url. */
            publicKey: {
                challenge: string;
                rpId: string;
                userVerification: string;
            };
        };
        /**
         * @description Browser assertion with a 16-byte account UUID handle.
         * @example {
         *       "id": "AQID",
         *       "rawId": "AQID",
         *       "type": "public-key",
         *       "response": {
         *         "clientDataJSON": "e30",
         *         "authenticatorData": "AQID",
         *         "signature": "AQID",
         *         "userHandle": "AAAAAAAAAAAAAAAAAAAAAA"
         *       }
         *     }
         */
        AuthAssertion: {
            id: components["schemas"]["AuthCredentialID"];
            rawId: components["schemas"]["AuthCredentialID"];
            /** @enum {string} */
            type: "public-key";
            /** @description Authenticator response with unpadded base64url binary fields. */
            response: {
                clientDataJSON: string;
                authenticatorData: string;
                signature: string;
                userHandle: string;
            };
        };
        /**
         * @description Unpadded base64url credential ID.
         * @example AQID
         */
        AuthCredentialID: string;
        /** @description First factor accepted. Complete sign-in or submit the credential or deletion proof for the initiating session. */
        AuthChallenge: {
            challenge: components["schemas"]["AuthChallengeValue"];
            /**
             * Format: date-time
             * @example 2027-01-01T10:05:00Z
             */
            expires_at: string;
        };
        AuthProviderChoice: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
        };
        AuthAuthorization: {
            /**
             * Format: uuid
             * @description Nonsecret UUIDv7 returned only for redirect mode. Keep in this tab until redemption.
             * @example 01942ae0-65ad-7111-8111-123456789abc
             */
            attempt_id?: string;
            /**
             * Format: uri
             * @example https://accounts.google.com/o/oauth2/v2/auth
             */
            authorization_url: string;
        };
        AuthCredentialIntent: {
            operation: components["schemas"]["AuthCredentialOperation"];
        };
        /**
         * @example register_passkey
         * @enum {string}
         */
        AuthCredentialOperation: "register_passkey" | "remove_passkey" | "link_oidc" | "unlink_oidc" | "change_password" | "setup_totp" | "disable_totp" | "regenerate_codes";
        AuthCredentialProvider: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            operation: components["schemas"]["AuthCredentialOperation"];
            /** @example google */
            provider: string;
        };
        AuthCredentialProof: {
            challenge?: components["schemas"]["AuthChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Single-use codes shown once on confirmation. */
        AuthRecoveryCodes: {
            /**
             * @example [
             *       "abcde-23456-789ab-cdef0",
             *       "abcde-23456-789ab-cdef1",
             *       "abcde-23456-789ab-cdef2",
             *       "abcde-23456-789ab-cdef3",
             *       "abcde-23456-789ab-cdef4",
             *       "abcde-23456-789ab-cdef5",
             *       "abcde-23456-789ab-cdef6",
             *       "abcde-23456-789ab-cdef7",
             *       "abcde-23456-789ab-cdef8",
             *       "abcde-23456-789ab-cdef9"
             *     ]
             */
            recovery_codes: string[];
        };
        AuthUnlinkInput: {
            /** @example google */
            provider: string;
            /**
             * @description Concrete issuer for Microsoft aliases. Required with the exact subject when unlinking an alias.
             * @example https://login.microsoftonline.com/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/v2.0
             */
            issuer?: string;
            /** @example member */
            subject: string;
            challenge?: components["schemas"]["AuthChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Password login input. */
        AuthCredentials: {
            email: components["schemas"]["AuthEmail"];
            /** @example synthetic example */
            password: string;
        };
        /**
         * @description At most 254 UTF-8 bytes before trimming whitespace.
         * @example reader@example.org
         */
        AuthEmail: string;
        /** @description Public account fields. The email may be unverified. */
        AuthAccount: {
            /**
             * Format: uuid
             * @example 01942af0-2450-7011-8802-818191919191
             */
            id: string;
            /** @example reader@example.org */
            email: string;
        };
        AuthReplacement: {
            challenge?: components["schemas"]["AuthChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
            /** @example different example */
            new_password: string;
        };
        /** @description Supply exactly one authenticator or recovery code. */
        AuthCompletion: {
            challenge: components["schemas"]["AuthChallengeValue"];
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Private setup material for the authenticator. */
        AuthProvisioning: {
            /**
             * Format: uri
             * @example otpauth://totp/Example:reader?secret=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
             */
            provisioning_uri: string;
            /**
             * Format: date-time
             * @example 2027-01-01T10:05:00Z
             */
            expires_at: string;
        };
        /** @description First proof for the pending secret. */
        AuthConfirmation: {
            totp_code: components["schemas"]["AuthAuthenticatorCode"];
        };
        /**
         * @description Pass the decoded options to navigator.credentials.create.
         * @example {
         *       "publicKey": {
         *         "challenge": "AQID",
         *         "rp": {
         *           "id": "example.org",
         *           "name": "Example"
         *         },
         *         "user": {
         *           "id": "AAAAAAAAAAAAAAAAAAAAAA",
         *           "name": "reader@example.org",
         *           "displayName": "Reader"
         *         },
         *         "pubKeyCredParams": [
         *           {
         *             "type": "public-key",
         *             "alg": -7
         *           }
         *         ],
         *         "authenticatorSelection": {
         *           "residentKey": "required",
         *           "userVerification": "required"
         *         },
         *         "attestation": "none"
         *       }
         *     }
         */
        AuthCreationOptions: {
            /** @description WebAuthn options with binary fields encoded as unpadded base64url. */
            publicKey: {
                challenge: string;
                rp: Record<string, never>;
                user: Record<string, never>;
                pubKeyCredParams: Record<string, never>[];
                authenticatorSelection: Record<string, never>;
                attestation: string;
            };
        };
        /**
         * @description Browser response to credential creation.
         * @example {
         *       "id": "AQID",
         *       "rawId": "AQID",
         *       "type": "public-key",
         *       "response": {
         *         "clientDataJSON": "e30",
         *         "attestationObject": "AQID",
         *         "transports": [
         *           "internal"
         *         ]
         *       }
         *     }
         */
        AuthAttestation: {
            id: components["schemas"]["AuthCredentialID"];
            rawId: components["schemas"]["AuthCredentialID"];
            /** @enum {string} */
            type: "public-key";
            /** @description Authenticator response with unpadded base64url binary fields. */
            response: {
                clientDataJSON: string;
                transports?: string[];
                attestationObject: string;
            };
        };
        /** @description Public credential metadata for the current account. */
        AuthPasskey: {
            id: components["schemas"]["AuthCredentialID"];
            /**
             * Format: date-time
             * @example 2030-01-01T00:00:00Z
             */
            created_at: string;
        };
        /** @description One page of credentials for the current account. */
        AuthPasskeys: {
            /**
             * @description The last returned credential ID if more items remain. Empty on the final page.
             * @example AQID
             */
            next_cursor: string;
            items: components["schemas"]["AuthPasskey"][];
        };
        AuthProviderLogin: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
        };
        AuthLinkInput: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
            challenge?: components["schemas"]["AuthChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthAuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        AuthReturnChallenge: {
            /**
             * @example credential
             * @enum {string}
             */
            kind: "login" | "credential" | "deletion";
            operation?: components["schemas"]["AuthCredentialOperation"];
            challenge: components["schemas"]["AuthChallengeValue"];
            /**
             * Format: date-time
             * @example 2026-01-01T12:05:00Z
             */
            expires_at: string;
        };
        /**
         * @description The stable name of an error.
         * @enum {string}
         */
        ProblemCode: "invalid_request" | "unauthenticated" | "forbidden" | "not_found" | "method_not_allowed" | "too_large" | "rate_limited" | "internal" | "unavailable" | "household_exists" | "account_already_in_household" | "account_connected" | "document_manager_required" | "confirm_document_transfer" | "documents_changed" | "balance_conflict" | "arrangement_conflict" | "not_manager" | "shares_changed" | "shares_exceed" | "application_exists" | "application_in_use" | "application_missing" | "application_rejected" | "connection_not_active" | "sync_limit_reached" | "bank_unavailable" | "bank_rate_limited" | "account_depot_linked" | "depot_busy" | "depot_part_linked" | "depot_part_unavailable" | "depot_currency_mismatch" | "depot_kind_mismatch" | "depot_account_unavailable" | "depot_unavailable" | "depot_rate_limited" | "account_exists" | "transaction_not_manual" | "preview_changed" | "import_balance_conflict" | "import_unreadable" | "import_wrong_account" | "import_too_many_rows" | "category_in_use" | "category_fixed" | "limit_reached" | "budget_exists" | "goal_account_used" | "project_closed" | "ai_unavailable" | "ai_switched_off" | "ai_changed" | "ai_forbidden" | "ai_limit" | "ai_unconfirmed" | "question_running" | "tax_mark_exists" | "tax_kind_exists" | "tax_kind_in_use" | "file_type_unsupported" | "file_storage_unavailable" | "interest_term_overlaps";
        /** @description An error, as application/problem+json. */
        Problem: {
            /**
             * @description A short text.
             * @example Not found
             */
            title: string;
            /**
             * @description The HTTP status.
             * @example 404
             */
            status: number;
            code: components["schemas"]["ProblemCode"];
            /**
             * @description What is wrong.
             * @example The request could not be read.
             */
            detail?: string;
            /**
             * Format: date-time
             * @description UTC time when a manual read can start again after sync_limit_reached, or Parqet can be read again after depot_rate_limited.
             * @example 2026-01-15T08:00:00Z
             */
            retry_at?: string;
        };
        /**
         * @description Whether a space belongs to one person or to a household.
         * @enum {string}
         */
        SpaceKind: "personal" | "household";
        /** @description A space. */
        SpaceRef: {
            /**
             * Format: uuid
             * @description The id of the space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            kind: components["schemas"]["SpaceKind"];
            /**
             * @description The name of the space.
             * @example Home
             */
            name: string;
        };
        /** @description The household of a person. */
        HouseholdRef: {
            /**
             * Format: uuid
             * @description The id of the household, which is also the id of its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
        };
        /** @description The signed-in person. */
        Me: {
            /**
             * @description Whether deleting this account requires email confirmation.
             * @example true
             */
            deletion_mail?: boolean;
            /**
             * Format: uuid
             * @description The id of the person.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
            /**
             * @description The name the household sees, empty without one.
             * @example Alex
             */
            name: string;
            /**
             * Format: uuid
             * @description The space of the own private accounts.
             * @example 01970000-0000-7000-8000-000000000001
             */
            personal_space_id: string;
            /** @description The household, or null. */
            household: components["schemas"]["HouseholdRef"] | null;
        };
        /** @description A member of a household. */
        Person: {
            /**
             * Format: uuid
             * @description The id of the person.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description The name.
             * @example Alex
             */
            name: string;
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
        };
        /** @description A household with its members. */
        Household: {
            /**
             * Format: uuid
             * @description The id of the household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
            /** @description Every member. All members are equal. */
            members: components["schemas"]["Person"][];
            /** @description Entries without sign-in or access. */
            people?: components["schemas"]["HouseholdPerson"][];
        };
        /** @description A person without sign-in. */
        HouseholdPerson: {
            /**
             * Format: uuid
             * @description The household entry.
             * @example 01970000-0000-7000-8000-000000000003
             */
            id: string;
            /**
             * @description The name shown to members.
             * @example Alex
             */
            name: string;
            /**
             * Format: uuid
             * @description The uploaded picture, when available.
             * @example 01970000-0000-7000-8000-000000000003
             */
            picture_id?: string;
            /**
             * Format: date-time
             * @description The revision read before editing.
             * @example 2026-01-01T00:00:00Z
             */
            updated_at: string;
            /**
             * @description Optional color.
             * @enum {string}
             */
            color?: "blue" | "green" | "red" | "orange";
            /** @description Registered IBANs. */
            ibans: string[];
        };
        /** @description Replacement values for an entry. */
        HouseholdPersonInput: {
            /**
             * @description A nonblank name.
             * @example Alex
             */
            name: string;
            /**
             * Format: date-time
             * @description The revision read before editing.
             * @example 2026-01-01T00:00:00Z
             */
            updated_at: string;
            /**
             * @description Optional color.
             * @enum {string}
             */
            color?: "blue" | "green" | "red" | "orange";
            /** @description Registered IBANs. */
            ibans: string[];
            /**
             * Format: uuid
             * @description Also register the counterparty IBAN of this visible household booking.
             * @example 01970000-0000-7000-8000-000000000003
             */
            transaction_id?: string;
        };
        /** @description The shares to reassign or leave unassigned. */
        RemoveHouseholdPersonInput: {
            /**
             * Format: date-time
             * @description The revision read before editing.
             * @example 2026-01-01T00:00:00Z
             */
            updated_at: string;
            /** @description One choice per positive share. */
            allocations: components["schemas"]["AllocationChoice"][];
        };
        /** @description Give the current share to one target or omit both targets to leave it unassigned. */
        AllocationChoice: {
            /**
             * Format: uuid
             * @description The household account.
             * @example 01970000-0000-7000-8000-000000000003
             */
            account_id: string;
            /**
             * @description Current share as shown on the account.
             * @example 40.00
             */
            percent: string;
            /**
             * Format: uuid
             * @description A member.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description Another entry.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
        };
        /** @description Amounts for one user or one entry, at current shares rounded per booking. */
        HouseholdComparison: {
            /**
             * @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date.
             * @example 1
             */
            excluded_bookings?: number;
            /**
             * @description Paid minus assigned cost this month.
             * @example 12.00
             */
            difference?: string;
            /**
             * @description Paid minus assigned cost since the beginning.
             * @example 12.00
             */
            total_difference?: string;
            /**
             * @description All shared spending this month before allocation.
             * @example 12.00
             */
            shared_cost?: string;
            /**
             * @description All shared spending before allocation.
             * @example 12.00
             */
            total_shared_cost?: string;
            /**
             * @description All contributions minus shared spending this month.
             * @example 12.00
             */
            balance?: string;
            /**
             * @description All contributions minus shared spending since the beginning.
             * @example 12.00
             */
            total_balance?: string;
            /**
             * Format: uuid
             * @description A member.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description An entry without sign-in.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * @description The currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description Contributions in the month.
             * @example 300.00
             */
            paid: string;
            /**
             * @description Costs in the month.
             * @example 400.00
             */
            cost: string;
            /**
             * @description All contributions.
             * @example 900.00
             */
            total_paid: string;
            /**
             * @description All costs.
             * @example 1200.00
             */
            total_cost: string;
        };
        /** @description The name of a household. */
        HouseholdInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Home
             */
            name: string;
        };
        /** @description Whom to invite. */
        InvitationInput: {
            /**
             * Format: uuid
             * @description An unclaimed entry in this household. Acceptance converts its allocations to member shares. An unavailable target returns not_found.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * @description The address of the person.
             * @example partner@example.com
             */
            email: string;
        };
        /**
         * @description What happened to an invitation.
         * @enum {string}
         */
        InvitationState: "open" | "accepted" | "declined" | "withdrawn" | "expired";
        /** @description An invitation of a household. */
        Invitation: {
            /**
             * Format: uuid
             * @description The id of the invitation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The invited address.
             * @example partner@example.com
             */
            email: string;
            state: components["schemas"]["InvitationState"];
            /**
             * @description Who invited.
             * @example Alex
             */
            invited_by_name: string;
            /**
             * Format: date-time
             * @description When it ends.
             * @example 2026-01-15T08:00:00Z
             */
            expires_at: string;
        };
        /** @description A page of Invitation entries. */
        InvitationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Invitation"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description An invitation to the signed-in person. */
        ReceivedInvitation: {
            /**
             * Format: uuid
             * @description The id of the invitation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            household_id: string;
            /**
             * @description Its name.
             * @example Home
             */
            household_name: string;
            /**
             * @description Who invited.
             * @example Alex
             */
            invited_by_name: string;
            /**
             * @description Their address.
             * @example user@example.com
             */
            invited_by_email: string;
            /**
             * Format: date-time
             * @description When it ends.
             * @example 2026-01-15T08:00:00Z
             */
            expires_at: string;
        };
        /** @description A page of ReceivedInvitation entries. */
        ReceivedInvitationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ReceivedInvitation"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The own application at a bank data provider. The private key is never returned. */
        BankApplication: {
            /**
             * @description A display name for this access.
             * @example Personal
             */
            name: string;
            /**
             * @description Number of connections using this access.
             * @example 2
             */
            connection_count: number;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The provider.
             * @example enablebanking
             */
            provider: string;
            /**
             * @description The id of the application at the provider.
             * @example 6f1c2a9e-1111-4222-8333-944455556666
             */
            application_id: string;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A page of BankApplication entries. */
        BankApplicationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["BankApplication"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
            /**
             * @description The redirect address to register for the application.
             * @example https://api.example.com/v1/bank-callback
             */
            redirect_url: string;
        };
        /** @description An application to add. */
        BankApplicationInput: {
            /**
             * @description A display name for this access.
             * @example Personal
             */
            name?: string;
            /**
             * @description The id of the application.
             * @example 6f1c2a9e-1111-4222-8333-944455556666
             */
            application_id: string;
            /**
             * @description The private RSA key of the application in PEM.
             * @example -----BEGIN PRIVATE KEY-----
             */
            private_key: string;
        };
        /** @description A bank that can be connected. */
        Bank: {
            /**
             * @description The name of the bank.
             * @example Stub Bank
             */
            name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            country: string;
            /**
             * @description The bank identifier code when the provider supplies one.
             * @example STUBDEFF
             */
            bic?: string;
            /**
             * Format: uuid
             * @description The logo of the bank. Missing when the provider names none.
             * @example 01970000-0000-7000-8000-000000000001
             */
            logo_id?: string;
        };
        /** @description The bank or broker that an account belongs to. */
        Institution: {
            /**
             * @description The name in the list of banks.
             * @example Stub Bank
             */
            name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            country: string;
        };
        /** @description A page of country codes. */
        BankCountryList: {
            /** @description The entries of this page. */
            items: string[];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A page of Bank entries. */
        BankList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Bank"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /**
         * @description pending: no consent yet. active: Cashflut can read. expired: the consent ended. revoked: the bank closed it.
         * @enum {string}
         */
        ConnectionState: "pending" | "active" | "expired" | "revoked";
        /**
         * @description The state of a sync.
         * @enum {string}
         */
        SyncState: "queued" | "running" | "succeeded" | "failed";
        /** @description The latest sync of a connection. */
        SyncRun: {
            state: components["schemas"]["SyncState"];
            /**
             * @description Why it failed: consent_expired, consent_revoked, consent_renewed, bank_rate_limited, bank_request_data_missing, bank_response_unreadable, bank_unavailable or internal.
             * @example bank_rate_limited
             */
            error_code: string | null;
            /**
             * @description New transactions.
             * @example 12
             */
            inserted: number;
            /**
             * Format: date-time
             * @description When it ended.
             * @example 2026-01-15T08:00:00Z
             */
            finished_at: string | null;
        };
        /** @description The connection of a person to a bank. */
        BankConnection: {
            /**
             * Format: uuid
             * @description Cashflut access for this connection.
             * @example 01970000-0000-7000-8000-000000000001
             */
            bank_application_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The bank.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            bank_country: string;
            state: components["schemas"]["ConnectionState"];
            /**
             * Format: date-time
             * @description When the consent ends.
             * @example 2026-01-15T08:00:00Z
             */
            consent_expires_at: string | null;
            /**
             * Format: date-time
             * @description The last successful sync.
             * @example 2026-01-15T08:00:00Z
             */
            last_synced_at: string | null;
            /** @description The latest sync, or null. */
            last_run: components["schemas"]["SyncRun"] | null;
            /**
             * Format: date-time
             * @description UTC retry time while the bank limits manual reads. Null otherwise.
             * @example 2026-01-15T08:00:00Z
             */
            next_sync_possible_at: string | null;
            /**
             * Format: date-time
             * @description When the next unattended sync is due given the rolling limits, spacing and unattended bank refusals. Null while no sync is planned: without an active consent, or while a sync waits or runs.
             * @example 2026-01-15T08:00:00Z
             */
            next_scheduled_sync_at: string | null;
            /**
             * Format: uuid
             * @description The logo of the bank, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            logo_id: string | null;
        };
        /** @description A page of BankConnection entries. */
        BankConnectionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["BankConnection"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The bank to connect. */
        BankConnectionInput: {
            /**
             * Format: uuid
             * @description Cashflut access ID. Required with multiple accesses.
             * @example 01970000-0000-7000-8000-000000000001
             */
            bank_application_id?: string;
            /**
             * @description The name from the list of banks.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            bank_country: string;
        };
        /**
         * @description A language of the web app.
         * @enum {string}
         */
        Language: "en-US" | "de-DE";
        /** @description How to return from the bank. */
        AuthorizeInput: {
            locale: components["schemas"]["Language"];
        };
        /** @description Where to give the consent. */
        Authorization: {
            /**
             * Format: uri
             * @description The page of the bank.
             * @example https://bank.example.com/consent
             */
            authorization_url: string;
        };
        /**
         * @description The service that reads the brokers.
         * @enum {string}
         */
        DepotProvider: "parqet";
        /**
         * @description pending: no consent yet. active: Cashflut can read. paused: Parqet has suspended the account, and Cashflut tries again each day. reconnect: Parqet refuses the access until the person consents again.
         * @enum {string}
         */
        DepotConnectionState: "pending" | "active" | "paused" | "reconnect";
        /**
         * @description Why the latest read failed. account_unavailable: Parqet has suspended the account. provider_unreadable: the answer has a form that Cashflut does not know. reconnect_required: the consent has ended or lacks a right.
         * @enum {string}
         */
        DepotReadError: "provider_unavailable" | "provider_rate_limited" | "provider_unreadable" | "account_unavailable" | "reconnect_required" | "internal";
        /**
         * @description What a part is for the person. securities: the priced positions. clearing: a clearing or reference account. savings: an instant-access savings account.
         * @enum {string}
         */
        DepotPartKind: "securities" | "clearing" | "savings";
        /**
         * @description securities: all open positions of a portfolio without cash. cash: one cash holding.
         * @enum {string}
         */
        DepotPartType: "securities" | "cash";
        /** @description An account that takes its value from a part of a portfolio. */
        DepotLink: {
            /**
             * @description The last portfolio label returned to the owner.
             * @example Savings
             */
            portfolio_name?: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Its name.
             * @example Depot
             */
            account_name: string;
            kind: components["schemas"]["DepotPartKind"];
            /**
             * @description The portfolio at Parqet.
             * @example 68dbc0b6cf3c111e1be1d411
             */
            portfolio_id: string;
            /**
             * @description The id of the part within its portfolio.
             * @example securities
             */
            part_id: string;
            /**
             * @description The currency of the part.
             * @example EUR
             */
            currency: string;
            /**
             * Format: date-time
             * @description When the link began.
             * @example 2026-01-15T08:00:00Z
             */
            started_at: string;
            /**
             * @description Whether the latest read gave no complete value for this part.
             * @example false
             */
            failed: boolean;
        };
        /** @description The access of a person to their portfolios at Parqet. It never holds a token. */
        DepotConnection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            provider: components["schemas"]["DepotProvider"];
            /**
             * @description The client id of the integration of the person. It is no secret.
             * @example 0196f3c2
             */
            client_id: string;
            state: components["schemas"]["DepotConnectionState"];
            /** @description Why the latest read failed, or null. */
            error_code: components["schemas"]["DepotReadError"] | null;
            /**
             * @description Whether Cashflut reads Parqet now.
             * @example false
             */
            reading: boolean;
            /**
             * Format: date-time
             * @description The latest read, whatever its result.
             * @example 2026-01-15T08:00:00Z
             */
            last_attempt_at: string | null;
            /**
             * Format: date-time
             * @description The latest read that Parqet answered in full.
             * @example 2026-01-15T08:00:00Z
             */
            last_success_at: string | null;
            /**
             * Format: date-time
             * @description When the next daily read is due. Null while none is planned.
             * @example 2026-01-15T08:00:00Z
             */
            next_read_at: string | null;
            /**
             * Format: date-time
             * @description Parqet asked Cashflut to send nothing before this time. Null otherwise.
             * @example 2026-01-15T08:00:00Z
             */
            retry_at: string | null;
            /** @description The accounts that take their value from this connection. */
            links: components["schemas"]["DepotLink"][];
        };
        /** @description A page of DepotConnection entries. */
        DepotConnectionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["DepotConnection"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
            /**
             * @description The exact redirect address to register for the integration at Parqet.
             * @example https://api.example.com/v1/depot-callback
             */
            redirect_url: string;
        };
        /** @description The integration that the person created at Parqet. */
        DepotConnectionInput: {
            /**
             * @description Its client id.
             * @example 0196f3c2
             */
            client_id: string;
        };
        /** @description The part that gives the value of the account. */
        DepotLinkInput: {
            /**
             * @description The portfolio at Parqet.
             * @example 68dbc0b6cf3c111e1be1d411
             */
            portfolio_id: string;
            /**
             * @description The id of the part within its portfolio.
             * @example securities
             */
            part_id: string;
            kind: components["schemas"]["DepotPartKind"];
        };
        /** @description A part of a portfolio that can give the value of one account. */
        DepotPart: {
            /**
             * @description The id of the part within its portfolio.
             * @example securities
             */
            id: string;
            type: components["schemas"]["DepotPartType"];
            /**
             * @description What Parqet calls it. Empty for the securities and for a holding without a name.
             * @example Tagesgeld
             */
            name: string;
            /**
             * @description The name of its sub-account at Parqet. Empty for the default one.
             * @example Other Positions
             */
            sub_account: string;
            /**
             * @description Its currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description Its value now. Null when Parqet gives no complete value. The account stays linked.
             * @example 1234.56
             */
            amount: string | null;
            /**
             * @description The open positions in it.
             * @example 12
             */
            positions: number;
            /**
             * @description Always false. Cash holdings count until the owner switches the account off.
             * @example false
             */
            excluded_by_default: boolean;
            /**
             * Format: uuid
             * @description The own account that this part gives the value of, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            linked_account_id: string | null;
        };
        /** @description A portfolio at Parqet. */
        DepotPortfolio: {
            /**
             * @description Its id at Parqet.
             * @example 68dbc0b6cf3c111e1be1d411
             */
            id: string;
            /**
             * @description Its name.
             * @example Scalable Capital
             */
            name: string;
            /**
             * @description Its currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description The brokers in it, as Parqet names them.
             * @example [
             *       "scalablecapital"
             *     ]
             */
            brokers: string[];
            /** @description The securities first, then each cash holding. */
            parts: components["schemas"]["DepotPart"][];
        };
        /** @description A page of DepotPortfolio entries. */
        DepotPortfolioList: {
            /** @description The entries of this page. */
            items: components["schemas"]["DepotPortfolio"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description An open position. A field that Parqet does not give is null. */
        DepotPosition: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Example Corp
             */
            name: string;
            /**
             * @description The ISIN.
             * @example US0000000002
             */
            isin: string | null;
            /**
             * @description The currency of the amounts.
             * @example EUR
             */
            currency: string;
            /**
             * @description The currency of the price before Parqet converted it. Null when it did not.
             * @example USD
             */
            quote_currency: string | null;
            /**
             * @description How many are held.
             * @example 1.234567
             */
            shares: string | null;
            /**
             * @description What one cost.
             * @example 98.5
             */
            purchase_price: string | null;
            /**
             * @description What one is worth.
             * @example 101.25
             */
            current_price: string | null;
            /**
             * @description What all are worth.
             * @example 125
             */
            value: string;
            /**
             * @description The gain or loss that is not realized.
             * @example 3.4
             */
            gain: string | null;
            /**
             * Format: date-time
             * @description The time of the price.
             * @example 2026-01-15T08:00:00Z
             */
            quoted_at: string | null;
        };
        /** @description A page of DepotPosition entries. */
        DepotPositionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["DepotPosition"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
            valuation: components["schemas"]["Valuation"];
        };
        /**
         * @description stored: a balance of a bank, of an import or entered by hand, with the bookings after it. depot: a snapshot of a depot connection.
         * @enum {string}
         */
        ValuationSource: "stored" | "depot";
        /**
         * @description available: the value is known. stale: the value is the last complete one and old. unavailable: no value is known, which is not zero.
         * @enum {string}
         */
        ValuationAvailability: "available" | "stale" | "unavailable";
        /**
         * @description read_failed: the latest read gave no complete value. read_missed: no complete read since the day before. quote_old: a price is more than three days old. broker_old: Parqet read the broker more than three days ago.
         * @enum {string}
         */
        StaleReason: "read_failed" | "read_missed" | "quote_old" | "broker_old";
        /** @description Where a value comes from and how old it is. */
        Valuation: {
            source: components["schemas"]["ValuationSource"];
            availability: components["schemas"]["ValuationAvailability"];
            /**
             * @description Whether a depot link gives the value now. After the link ended, the last value stands with its day.
             * @example true
             */
            linked: boolean;
            /**
             * @description The day of the value. Null without one.
             * @example 2026-01-15
             */
            as_of: string | null;
            /**
             * Format: date-time
             * @description When Cashflut read the value from Parqet. Null for a stored balance.
             * @example 2026-01-15T08:00:00Z
             */
            fetched_at: string | null;
            /**
             * Format: date-time
             * @description When Parqet read the broker. Null when Parqet does not say.
             * @example 2026-01-15T08:00:00Z
             */
            broker_read_at: string | null;
            /**
             * Format: date-time
             * @description The oldest price in the value. Null when one is not known.
             * @example 2026-01-15T08:00:00Z
             */
            quoted_at: string | null;
            /** @description Why the value is old. Empty unless stale. */
            stale_reasons: components["schemas"]["StaleReason"][];
        };
        /**
         * @description The kind of an account.
         * @enum {string}
         */
        AccountKind: "current" | "savings" | "fixed_term" | "card" | "loan" | "cash" | "depot" | "other";
        /** @description The part of a household account that counts for a member. */
        Share: {
            /**
             * Format: uuid
             * @description The member.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description Their name. Empty when the sign-in provider gives none.
             * @example Alex
             */
            name: string;
            /**
             * @description Their address.
             * @example alex@example.com
             */
            email: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /** @description The latest balance of an account. */
        Balance: {
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * @description The balance.
             * @example 1234.56
             */
            amount: string;
            /**
             * @description The day of the balance.
             * @example 2026-01-15
             */
            as_of: string;
            /** @description Left out for a balance stored before Cashflut kept its source, and for a value from a depot, which the valuation of the account names. */
            source?: components["schemas"]["BalanceSource"];
        };
        /** @description A dated balance in its stored currency. */
        ExportBalance: {
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * @description The currency of this balance.
             * @example EUR
             */
            currency: string;
            /**
             * @description The balance.
             * @example 1234.56
             */
            amount: string;
            /**
             * @description The day of the balance.
             * @example 2026-01-15
             */
            as_of: string;
        };
        /** @description The balance and own share in one currency. */
        AccountBalance: {
            /**
             * @description Decimal my balance in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            my_balance_eur?: string;
            /**
             * @description The currency of this balance.
             * @example EUR
             */
            currency: string;
            /** @description Null before a balance is known. */
            balance: components["schemas"]["Balance"] | null;
            /**
             * @description The own part of the balance, rounded to two digits.
             * @example 617.28
             */
            my_balance: string | null;
            /** @description Only shown to the manager of a connected account. */
            state?: components["schemas"]["BalanceState"];
            /**
             * @description True when the manager of a connected account may enter this balance, because a complete read of the bank brought none.
             * @example true
             */
            entry_allowed?: boolean;
        };
        /** @description A bank account. */
        Account: {
            /**
             * @description Decimal my balance in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            my_balance_eur?: string;
            /**
             * Format: uuid
             * @description The parent connection in the management list.
             * @example 01970000-0000-7000-8000-000000000001
             */
            connection_id?: string;
            /**
             * Format: uuid
             * @description Another enabled account that may represent the same money.
             * @example 01970000-0000-7000-8000-000000000001
             */
            counterpart_id?: string;
            /**
             * @description Whether the account counts and is updated. Returned in the management list.
             * @example true
             */
            enabled?: boolean;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name.
             * @example Current account
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description Entries skipped in the last fully fetched period. Only shown to the connection owner when positive.
             * @example 2
             */
            unreadable_entries?: number;
            /**
             * @description The suggested name made of the bank and the kind of account, shown only to the manager when available.
             * @example Example Bank, Savings account
             */
            bank_name?: string;
            /** @description The bank default, shown only to the manager when available. */
            bank_kind?: components["schemas"]["AccountKind"];
            /**
             * @description True when the bank does not say clearly which kind the account is. Setting kind, also to the shown value, or reset_kind confirms it. Only shown to the manager.
             * @example true
             */
            kind_confirmation_needed?: boolean;
            /**
             * @description Whether the manager keeps a chosen name. Only present with bank_name.
             * @example true
             */
            name_overridden?: boolean;
            /**
             * @description Whether the manager keeps a chosen kind. Only present with bank_kind.
             * @example false
             */
            kind_overridden?: boolean;
            /**
             * @description True when EUR is for display only. Manual transactions and balances need an established currency.
             * @example true
             */
            currency_defaulted?: boolean;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN, or null.
             * @example DE89370400440532013000
             */
            iban: string | null;
            space: components["schemas"]["SpaceRef"];
            managed_by: components["schemas"]["Person"];
            /** @description Shares for entries without sign-in. Omitting these on edits preserves them. Duplicate targets return invalid_request. Combined shares over 100 return shares_exceed. */
            person_shares?: components["schemas"]["PersonShare"][];
            /** @description The shares of a household account. Empty for a personal account. */
            shares: components["schemas"]["Share"][];
            /**
             * @description The own share. A personal account counts 100.
             * @example 50.00
             */
            my_share_percent: string;
            /**
             * @description What no member holds.
             * @example 0.00
             */
            unassigned_percent: string;
            /**
             * @description One entry per currency in code order. For several currencies the account currency is XXX and both scalar balances are null.
             * @example [
             *       {
             *         "currency": "EUR",
             *         "balance": {
             *           "amount": "100",
             *           "as_of": "2026-01-15"
             *         },
             *         "my_balance": "25.00"
             *       },
             *       {
             *         "currency": "USD",
             *         "balance": null,
             *         "my_balance": null
             *       }
             *     ]
             */
            balances: components["schemas"]["AccountBalance"][];
            /** @description Null before a balance is known. */
            balance: components["schemas"]["Balance"] | null;
            /**
             * @description The own part of the balance, rounded to two digits.
             * @example 617.28
             */
            my_balance: string | null;
            /**
             * @description Whether the own bank connection reads this account. False for accounts of others.
             * @example true
             */
            connected: boolean;
            /** @description The state of the own connection, or null. */
            connection_state: components["schemas"]["ConnectionState"] | null;
            /**
             * Format: date-time
             * @description The last sync of the own connection.
             * @example 2026-01-15T08:00:00Z
             */
            synced_at: string | null;
            valuation?: components["schemas"]["Valuation"];
            /** @description The bank or broker of the account, or null. Everybody who sees the account sees it. It is not bank_name, the label that the bank gives the account. */
            institution: components["schemas"]["Institution"] | null;
            /**
             * Format: uuid
             * @description The logo of the institution, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            logo_id: string | null;
            /**
             * Format: uuid
             * @description The uploaded picture, or null. It goes before the logo. A new upload has a new id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            picture_id: string | null;
        };
        /** @description A page of Account entries. */
        AccountList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Account"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /**
         * @description Set at least one field or request a reset with true. Setting and resetting the same field or resetting without a bank default is invalid, and so is setting and clearing the institution.
         * @example {
         *       "name": "Home"
         *     }
         * @example {
         *       "kind": "fixed_term"
         *     }
         * @example {
         *       "name": "Reserve",
         *       "reset_kind": true
         *     }
         * @example {
         *       "reset_name": true
         *     }
         * @example {
         *       "institution": {
         *         "name": "Stub Bank",
         *         "country": "DE"
         *       }
         *     }
         * @example {
         *       "clear_institution": true
         *     }
         */
        AccountInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Home
             */
            name?: string;
            kind?: components["schemas"]["AccountKind"];
            /**
             * @description Follow the suggested name again.
             * @example true
             */
            reset_name?: boolean;
            /**
             * @description Follow the bank’s account kind again.
             * @example true
             */
            reset_kind?: boolean;
            /** @description The bank or broker of an account without a bank connection. */
            institution?: components["schemas"]["Institution"];
            /**
             * @description Forget the bank or broker.
             * @example true
             */
            clear_institution?: boolean;
        };
        /** @description A picture for an account. */
        AccountPictureInput: {
            /**
             * Format: binary
             * @description A PNG or JPEG file of at most 1 MiB and 2000 pixels per side.
             */
            file: string;
        };
        /** @description A percentage for one entry without sign-in. */
        PersonShare: {
            /**
             * Format: uuid
             * @description The member.
             * @example 01970000-0000-7000-8000-000000000001
             */
            person_id: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /** @description A share to set. */
        ShareInput: {
            /**
             * Format: uuid
             * @description The member.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /** @description One atomic change to shared accounts. */
        HouseholdSharesInput: {
            /** @description Distinct accounts of this household. */
            accounts: components["schemas"]["AccountSplit"][];
        };
        /** @description Shares when editing began. Include zero shares. The total may be less than 100 percent. */
        OriginalSplit: {
            /** @description Every signed-in member. */
            shares: components["schemas"]["ShareInput"][];
            /** @description Every person without sign-in. */
            person_shares: components["schemas"]["PersonShare"][];
        };
        /** @description Complete split for one account. */
        AccountSplit: {
            original: components["schemas"]["OriginalSplit"];
            /**
             * Format: uuid
             * @description Shared account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /** @description Every signed-in member. */
            shares: components["schemas"]["ShareInput"][];
            /** @description Every person without sign-in. */
            person_shares: components["schemas"]["PersonShare"][];
        };
        /** @description Where an account belongs. */
        AssignmentInput: {
            /**
             * Format: uuid
             * @description The household, or null to take the account back.
             * @example 01970000-0000-7000-8000-000000000001
             */
            household_id: string | null;
            /** @description Shares for entries without sign-in. Omitting these on edits preserves them. Duplicate targets return invalid_request. Combined shares over 100 return shares_exceed. */
            person_shares?: components["schemas"]["PersonShare"][];
            /** @description The shares. Left out on assignment, the members get equal parts. */
            shares?: components["schemas"]["ShareInput"][];
        };
        /** @description Set the payer for a recipient or remove the rule with null. */
        RepaymentRule: {
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Recipient.
             * @example Employer
             */
            recipient: string;
            /**
             * @description Payer.
             * @example Shop
             */
            payer: string | null;
        };
        /** @description Opt in only after confirming three different payments. */
        RepaymentPayer: {
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Payer.
             * @example Employer
             */
            payer: string;
            /**
             * @description Enabled.
             * @example true
             */
            enabled: boolean;
        };
        /** @description Outstanding across all pages. */
        RepaymentTotal: {
            /**
             * @description Currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description Amount.
             * @example 40.00
             */
            amount: string;
        };
        /** @description An expected repayment. */
        OpenPurchase: {
            /** @description Decimal amount at the booking date in EUR reporting. Absent without an eligible ECB rate. */
            remaining_eur?: string;
            /** @description Decimal amount at the booking date in EUR reporting. Absent without an eligible ECB rate. */
            booked_eur?: string;
            /**
             * Format: uuid
             * @description Id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Age days.
             * @example 3
             */
            age_days: number;
            /**
             * @description Recipient.
             * @example Employer
             */
            recipient: string;
            /**
             * @description Payer.
             * @example Employer
             */
            payer: string;
            /**
             * @description Currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description Booked.
             * @example 40.00
             */
            booked: string;
            /**
             * @description Remaining.
             * @example 40.00
             */
            remaining: string;
        };
        /** @description An exact match to review. */
        RepaymentProposal: {
            /**
             * Format: uuid
             * @description Id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Payer.
             * @example Employer
             */
            payer: string;
            /**
             * @description Currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description Amount.
             * @example 40.00
             */
            amount: string;
            /**
             * @description Receipt-specific reference for detecting a change of payer.
             * @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
             */
            payer_reference: string;
            allocation: components["schemas"]["ReviewedAllocation"];
        };
        /** @description A recipient rule or payer switch. A null recipient identifies a switch. */
        RepaymentSetting: {
            /**
             * Format: uuid
             * @description Id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Recipient.
             * @example Shop
             */
            recipient: string | null;
            /**
             * @description Payer.
             * @example Employer
             */
            payer: string;
            /**
             * @description Enabled.
             * @example true
             */
            enabled: boolean;
            /**
             * @description Confirmations.
             * @example 3
             */
            confirmations: number;
        };
        /** @description Outgoing bookings that would receive this expectation. */
        RepaymentPreview: {
            /**
             * @description Count.
             * @example 3
             */
            count: number;
        };
        /** @description A link on accounts you manage. */
        ExportRepayment: {
            /**
             * Format: uuid
             * @description Id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description Payment id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            payment_id: string;
            /**
             * Format: uuid
             * @description Purchase id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            purchase_id: string;
            /**
             * @description Amount.
             * @example 40.00
             */
            amount: string;
            /**
             * @description Source.
             * @example Employer
             */
            source: string;
            /**
             * @description End reason.
             * @example Shop
             */
            end_reason: string | null;
        };
        /** @description An expected repayment or manual clear. */
        ExportExpectation: {
            /**
             * Format: uuid
             * @description Space id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description Purchase id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            purchase_id: string;
            /**
             * @description Payer.
             * @example Shop
             */
            payer: string | null;
            /**
             * @description Source.
             * @example Employer
             */
            source: string;
        };
        /** @description List purchases awaiting repayment. */
        OpenPurchaseList: {
            /** @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date. */
            excluded_bookings?: number;
            /**
             * @description Items.
             * @example []
             */
            items: components["schemas"]["OpenPurchase"][];
            /**
             * @description Next cursor.
             * @example abc
             */
            next_cursor: string | null;
            /**
             * @description Totals.
             * @example []
             */
            totals: components["schemas"]["RepaymentTotal"][];
        };
        /** @description List exact payment matches. */
        RepaymentProposalList: {
            /**
             * @description Items.
             * @example []
             */
            items: components["schemas"]["RepaymentProposal"][];
            /**
             * @description Next cursor.
             * @example abc
             */
            next_cursor: string | null;
        };
        /** @description List recipient rules and payer switches. */
        RepaymentSettingList: {
            /**
             * @description Items.
             * @example []
             */
            items: components["schemas"]["RepaymentSetting"][];
            /**
             * @description Next cursor.
             * @example abc
             */
            next_cursor: string | null;
        };
        /** @description One part of a payment. */
        RepaymentPart: {
            /**
             * Format: uuid
             * @description The purchase.
             * @example 01970000-0000-7000-8000-000000000001
             */
            purchase_id: string;
            /**
             * @description Positive amount paid back.
             * @example 40.00
             */
            amount: string;
        };
        /** @description One incoming payment. */
        RepaymentInput: {
            /**
             * Format: uuid
             * @description The incoming booking.
             * @example 01970000-0000-7000-8000-000000000002
             */
            payment_id: string;
            /**
             * Format: uuid
             * @description Space where the link is visible.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The purchases covered by the payment.
             * @example [
             *       {
             *         "purchase_id": "01970000-0000-7000-8000-000000000003",
             *         "amount": "40.00"
             *       }
             *     ]
             */
            parts: components["schemas"]["RepaymentPart"][];
        };
        /** @description One part of a payment. */
        ReviewedPart: {
            /**
             * @description Purchase recipient shown when reviewing a suggestion.
             * @example Rail
             */
            recipient: string;
            /**
             * @description Date of the proposed purchase.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * Format: uuid
             * @description The purchase.
             * @example 01970000-0000-7000-8000-000000000001
             */
            purchase_id: string;
            /**
             * @description Positive amount paid back.
             * @example 40.00
             */
            amount: string;
        };
        /** @description One incoming payment. */
        ReviewedAllocation: {
            /**
             * Format: uuid
             * @description The incoming booking.
             * @example 01970000-0000-7000-8000-000000000002
             */
            payment_id: string;
            /**
             * Format: uuid
             * @description Space where the link is visible.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The purchases covered by the payment.
             * @example [
             *       {
             *         "purchase_id": "01970000-0000-7000-8000-000000000003",
             *         "amount": "40.00",
             *         "recipient": "Rail",
             *         "booking_date": "2026-01-15"
             *       }
             *     ]
             */
            parts: components["schemas"]["ReviewedPart"][];
        };
        /** @description A manual expectation. */
        RepaymentExpectationInput: {
            /**
             * @description Expected payer, or null when cleared.
             * @example Employer
             */
            payer: string | null;
            /**
             * Format: uuid
             * @description Space where the link is visible.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
        };
        /** @description The other booking. */
        RepaymentLink: {
            /**
             * Format: uuid
             * @description Allocation to undo.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The linked booking.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * Format: uuid
             * @description Space where the link is visible.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Positive amount paid back.
             * @example 40.00
             */
            amount: string;
            /**
             * @description Booking date.
             * @example 2026-03-01
             */
            booking_date: string;
            /**
             * @description Manual or automatic.
             * @example manual
             */
            source: string;
        };
        /** @description Amounts as magnitudes in the booking currency. */
        RepaymentDetails: {
            /**
             * @description A private link ended because a booking, share or access changed.
             * @example false
             */
            needs_review?: boolean;
            /**
             * @description Full booking.
             * @example 100.00
             */
            booked: string;
            /**
             * @description Linked in this space.
             * @example 40.00
             */
            allocated: string;
            /**
             * @description Remaining in this space.
             * @example 60.00
             */
            available: string;
            /**
             * @description Available for a private link.
             * @example 30.00
             */
            personal_available: string;
            /**
             * @description Expected payer, or null when cleared.
             * @example Employer
             */
            payer: string | null;
            /** @description Active links visible to you. */
            links: components["schemas"]["RepaymentLink"][];
        };
        /** @description The effective target or an explicit removal. */
        RecurringLink: {
            /**
             * Format: uuid
             * @description Contract or income.
             * @example 01970000-0000-7000-8000-000000000001
             */
            target_id?: string;
            /**
             * @description Name of the record.
             * @example Rent
             */
            name?: string;
            /**
             * @description Counts as paid.
             * @example true
             */
            active: boolean;
            /**
             * @description The linked schedule settles through household contributions and has no individual payment history.
             * @example true
             */
            history_unavailable?: boolean;
            /**
             * @description Chosen by a person.
             * @example true
             */
            explicit: boolean;
            /**
             * @description Incoming booking.
             * @example true
             */
            income: boolean;
            /**
             * @description The occurrence this payment satisfies.
             * @example 2026-01-15
             */
            due_on?: string;
            /**
             * @description Reason for an inactive link.
             * @example currency
             * @enum {string}
             */
            reason?: "removed" | "currency" | "ineligible";
        };
        /** @description Assign or move one payment. Omit the target to reserve it against automatic matching. */
        PaymentChoice: {
            /**
             * Format: uuid
             * @description The new contract or income.
             * @example 01970000-0000-7000-8000-000000000001
             */
            target_id?: string;
            /**
             * @description Use this booking as the new pattern from its date.
             * @example true
             */
            future: boolean;
            /**
             * @description Choose a due date for this payment. Defaults to the nearest occurrence, earlier on a tie.
             * @example 2026-01-15
             */
            due_on?: string;
            /**
             * Format: uuid
             * @description Confirm the new manager of the documents.
             * @example 01970000-0000-7000-8000-000000000001
             */
            document_recipient_id?: string;
        };
        /** @description A compatible recurring record. */
        PaymentCandidate: {
            /**
             * Format: uuid
             * @description Record identifier.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Name.
             * @example Rent
             */
            name: string;
            /**
             * Format: uuid
             * @description Paying or receiving account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Expected amount.
             * @example 120.00
             */
            amount: string;
            /**
             * @description Nearest scheduled date.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * @description Matches the current pattern.
             * @example true
             */
            matches: boolean;
        };
        /** @description Ranked candidates and suggested interval. Use the booking to prefill the other fields. */
        PaymentOptions: {
            /**
             * @description An incoming booking.
             * @example true
             */
            income: boolean;
            /**
             * @description Detected interval.
             * @example monthly
             * @enum {string}
             */
            interval?: "monthly" | "quarterly" | "yearly";
            /** @description Candidates, strongest match first. */
            items: components["schemas"]["PaymentCandidate"][];
        };
        /** @description Additional fields on a single booking, when supplied by the bank. Monetary values and rates are decimal strings. */
        BankDetails: {
            /**
             * @description The debtor name supplied by the bank.
             * @example Example payer
             */
            debtor_name?: string;
            /**
             * @description The creditor name supplied by the bank.
             * @example Example recipient
             */
            creditor_name?: string;
            /**
             * @description The transaction date supplied by the bank.
             * @example 2026-03-01
             */
            transaction_date?: string;
            /**
             * @description The reference number supplied by the bank.
             * @example 12345
             */
            reference_number?: string;
            /**
             * @description The entry reference supplied by the bank.
             * @example ABC
             */
            entry_reference?: string;
            /**
             * @description The end to end id supplied by the bank.
             * @example AB1
             */
            end_to_end_id?: string;
            /**
             * @description The bank description supplied by the bank.
             * @example Standing order
             */
            bank_description?: string;
            /**
             * @description The bank subcode supplied by the bank.
             * @example STO
             */
            bank_subcode?: string;
            /**
             * @description The note supplied by the bank.
             * @example Invoice
             */
            note?: string;
            /**
             * @description The original amount supplied by the bank.
             * @example 24.50
             */
            original_amount?: string;
            /**
             * @description The original currency supplied by the bank.
             * @example USD
             */
            original_currency?: string;
            /**
             * @description The exchange rate supplied by the bank.
             * @example 1.023456
             */
            exchange_rate?: string;
            /**
             * @description The unit currency supplied by the bank.
             * @example EUR
             */
            unit_currency?: string;
            /**
             * @description The rate type supplied by the bank.
             * @example SPOT
             */
            rate_type?: string;
            /**
             * @description The balance after supplied by the bank.
             * @example 125.00
             */
            balance_after?: string;
            /**
             * @description The balance currency supplied by the bank.
             * @example EUR
             */
            balance_currency?: string;
        };
        /** @description A booked transaction. */
        Transaction: {
            /**
             * @description Original decimal amount reported by the bank, when available in EUR reporting. The booked amount determines the valuation.
             * @example 45.00
             */
            original_amount?: string;
            /**
             * @description Currency of the bank's original amount in EUR reporting.
             * @example USD
             */
            original_currency?: string;
            /**
             * @description Signed decimal in EUR at the booking date using the last ECB rate on or before that date. Absent without a valuation or outside EUR reporting.
             * @example -36.00
             */
            amount_eur?: string;
            /**
             * @description Sum of valued bookings on this date across all filtered pages, in EUR. Absent if none have a valuation.
             * @example -32.00
             */
            day_total_eur?: string;
            /**
             * @description Signed booked sums by currency for this date across all filtered pages, excluding pending entries.
             * @example {
             *       "EUR": "-11.60",
             *       "USD": "20.00"
             *     }
             */
            day_totals?: {
                [key: string]: string;
            };
            /**
             * @description Signed sum of all booked entries matching the list filters on this booking date in this currency, before pagination. Excludes pending entries.
             * @example -11.60
             */
            day_total?: string;
            /**
             * @description Number of matching bookings across all dates and currencies before pagination.
             * @example 50
             */
            filtered_count?: number;
            recurring_link?: components["schemas"]["RecurringLink"];
            bank_details?: components["schemas"]["BankDetails"];
            repayment?: components["schemas"]["RepaymentDetails"];
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Whether the payment moves money between own accounts, independently of manual categorization.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * @description The IBAN of the account when known.
             * @example DE89370400440532013000
             */
            own_iban?: string;
            /**
             * @description Its name.
             * @example Current account
             */
            account_name: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The day it was booked.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The counterparty IBAN. Only bank bookings and imports matched by the bank can identify a private account of a household member.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * Format: uuid
             * @description The uniquely matched entry without sign-in.
             * @example 01970000-0000-7000-8000-000000000003
             */
            matched_person_id?: string;
            /**
             * Format: uuid
             * @description The uniquely matched member on a visible household booking. Absent for ambiguous matches and transfers between household accounts.
             * @example 01940000-0000-7000-8000-000000000001
             */
            matched_user_id?: string;
            /**
             * @description An explicit category prevents the matched payment from counting as a contribution. Set the contribution category to confirm.
             * @example true
             */
            contribution_conflict?: boolean;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
            /**
             * @description The code of the bank for the kind of booking.
             * @example PMNT
             */
            bank_code: string;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string;
            source: components["schemas"]["TransactionSource"];
            /**
             * Format: uuid
             * @description The category, or null for Unsorted.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string | null;
            /**
             * @description Confidence reported by the model.
             * @example 99
             */
            ai_raw_score?: number;
            /**
             * @description Confidence after local adjustments.
             * @example 95
             */
            ai_score?: number;
            /**
             * Format: uuid
             * @description Run that applied the active category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            ai_run_id?: string;
            /**
             * Format: date-time
             * @description When the server applied the category.
             * @example 2026-12-29T11:00:00Z
             */
            ai_applied_at?: string;
            /** @description How the category came about, or null when nothing sorted it. */
            category_source: components["schemas"]["CategorySource"] | null;
            /** @description A category that waits for a person, or null. Only a transaction that nothing sorted has one. */
            suggestion: components["schemas"]["CategorySuggestion"] | null;
            /** @description The projects of the own spaces that hold it, the personal one first. */
            project_ids: string[];
            /**
             * Format: uuid
             * @description The own tax mark, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            tax_mark_id: string | null;
        };
        /**
         * @description Who suggested the category.
         * @enum {string}
         */
        SuggestionSource: "ai";
        /** @description A suggested category. It counts nowhere until a person sets it. */
        CategorySuggestion: {
            /**
             * @description Confidence reported by the model.
             * @example 99
             */
            ai_raw_score?: number;
            /**
             * @description Confidence after local adjustments.
             * @example 95
             */
            ai_score?: number;
            /**
             * Format: uuid
             * @description The suggested category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            source: components["schemas"]["SuggestionSource"];
        };
        /** @description The model of the installation and the switches of the own spaces. */
        AiStatus: {
            /**
             * @description Whether the operator set up a model.
             * @example true
             */
            available: boolean;
            /**
             * @description The name of the model, or null without one.
             * @example example-model
             */
            model: string | null;
            /**
             * @description Tokens of the whole installation today, in UTC.
             * @example 1200
             */
            tokens_used: number;
            /**
             * @description The budget of a day for the whole installation, or null without a model.
             * @example 200000
             */
            daily_tokens: number | null;
            /** @description The own spaces. */
            spaces: components["schemas"]["AiSpace"][];
        };
        /** @description The switch of a space. */
        AiSpace: {
            /**
             * Format: uuid
             * @description The space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Allow automatic sorting after every member acknowledges it. Defaults to true. Omit to keep the current value.
             * @example true
             */
            auto_apply?: boolean;
            /**
             * @description Minimum adjusted score for automatic sorting. Defaults to 95. Omit to keep the current value.
             * @example 95
             */
            auto_apply_threshold?: number;
            /**
             * @description Whether the model suggests categories for it.
             * @example true
             */
            enabled: boolean;
            /**
             * Format: uuid
             * @description The revision of the disclosure.
             * @example 01970000-0000-7000-8000-000000000001
             */
            revision?: string;
            /**
             * @description Effective source, or none.
             * @example own
             */
            source?: string;
            /**
             * @description The wire protocol.
             * @example openai
             */
            provider?: string;
            /**
             * @description The recipient address without credentials.
             * @example https://ai.example.com/v1
             */
            destination?: string;
            /**
             * @description The selected model.
             * @example example
             */
            model?: string;
            /**
             * @description Whether a space key is stored.
             * @example true
             */
            has_key?: boolean;
            /**
             * Format: uuid
             * @description The member who supplied the key.
             * @example 01970000-0000-7000-8000-000000000001
             */
            supplier_id?: string;
            /**
             * @description Whether own models are permitted.
             * @example true
             */
            allow_own?: boolean;
            /**
             * @description Whether the operator admits this space.
             * @example true
             */
            allow_operator?: boolean;
            /**
             * @description Whether you confirmed this revision.
             * @example true
             */
            confirmed?: boolean;
            /**
             * @description Whether any current member still needs to confirm.
             * @example false
             */
            pending?: boolean;
            /**
             * @description Whether you acknowledged automatic sorting for this revision.
             * @example true
             */
            automation_confirmed?: boolean;
            /**
             * @description Whether any member still needs to acknowledge automatic sorting.
             * @example false
             */
            automation_pending?: boolean;
            /**
             * @description Tokens charged to this source today in UTC.
             * @example 123
             */
            tokens_used?: number;
            /**
             * @description Optional shared allowance for the space.
             * @example 25000
             */
            daily_tokens?: number;
        };
        /** @description The disclosure you saw. */
        AiConfirmation: {
            /**
             * Format: uuid
             * @description The revision of the disclosure.
             * @example 01970000-0000-7000-8000-000000000001
             */
            revision: string;
            /**
             * @description Set true after reading that Cashflut can apply categories automatically. Omitting this leaves any acknowledgment unchanged.
             * @example true
             */
            acknowledge_automation?: boolean;
        };
        /** @description Keep omits the key. Replace requires a key. Selected tests only the current model. Delete the model to remove its key. */
        AiDraft: {
            /**
             * Format: uuid
             * @description The revision of the disclosure.
             * @example 01970000-0000-7000-8000-000000000001
             */
            revision: string;
            /**
             * @description The provider protocol.
             * @example openai
             * @enum {string}
             */
            provider: "openai" | "claude";
            /**
             * @description Public HTTPS base address without credentials.
             * @example https://ai.example.com/v1
             */
            endpoint: string;
            /**
             * @description The model name.
             * @example example
             */
            model: string;
            /**
             * @description How to handle the key.
             * @example keep
             * @enum {string}
             */
            action: "keep" | "replace" | "selected";
            /**
             * @description Only for replacement.
             * @example example
             */
            key?: string;
        };
        /** @description A synthetic test without provider response text. */
        AiDiagnostic: {
            /**
             * @description Success or a safe diagnostic such as refused, tools, schema or unreachable.
             * @example success
             */
            result: string;
        };
        /** @description The switch to set. */
        AiSpaceInput: {
            /**
             * @description Allow automatic sorting after every member acknowledges it. Defaults to true. Omit to keep the current value.
             * @example true
             */
            auto_apply?: boolean;
            /**
             * @description Minimum adjusted score for automatic sorting. Defaults to 95. Omit to keep the current value.
             * @example 95
             */
            auto_apply_threshold?: number;
            /**
             * @description On or off.
             * @example true
             */
            enabled: boolean;
        };
        /** @description A page of Transaction entries. */
        TransactionList: {
            /**
             * @description In EUR reporting, the number of matching bookings without a valuation before pagination.
             * @example 1
             */
            excluded_bookings?: number;
            /** @description The entries of this page. */
            items: components["schemas"]["Transaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /**
         * @description A kind of booking that a client shows in its own language. income and expense say only the direction.
         * @enum {string}
         */
        TitleKey: "interest" | "card_payment" | "transfer" | "buy" | "sell" | "income" | "expense";
        /**
         * @description Where a balance comes from. bank: the bank reported it. transaction: the bank reported it with its latest booking. manual: the manager entered it. import: a file holds it.
         * @enum {string}
         */
        BalanceSource: "bank" | "transaction" | "manual" | "import";
        /**
         * @description What the last read of the bank says about a balance. waiting: no read has ended yet. failed: the last read did not end. supplied: the bank gave it. missing: a complete read brought none.
         * @enum {string}
         */
        BalanceState: "waiting" | "failed" | "supplied" | "missing";
        /**
         * @description Where a transaction comes from: the bank, an imported file or an entry by hand.
         * @enum {string}
         */
        TransactionSource: "bank" | "import" | "manual";
        /** @description A manual account to add. */
        AccountCreateInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Cash box
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description ISO 4217 currency of the opening balance. Manual accounts cannot use XXX.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN, or nothing. Cash has none.
             * @example DE89370400440532013000
             */
            iban?: string;
            /**
             * @description The balance now.
             * @example 50.00
             */
            balance: string;
            /**
             * @description Today where the person is.
             * @example 2026-01-15
             */
            date: string;
        };
        /** @description The balance as it is now. */
        BalanceInput: {
            /**
             * @description The balance now.
             * @example 50.00
             */
            amount: string;
            /**
             * @description Today where the person is.
             * @example 2026-01-15
             */
            date: string;
            /**
             * @description ISO 4217. A currency of the account. Needed when the account holds several or none yet.
             * @example EUR
             */
            currency?: string;
        };
        /** @description A transaction entered by hand. The currency is the one of the account. */
        TransactionInput: {
            /**
             * @description The day of the entry.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent. Not zero.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The other side. One of counterparty and purpose is filled.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description What it was for.
             * @example Bread
             */
            purpose: string;
        };
        /** @description A transaction to enter by hand. The currency is the one of the account. */
        TransactionCreateInput: {
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The day of the entry.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent. Not zero.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The other side. One of counterparty and purpose is filled.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description What it was for.
             * @example Bread
             */
            purpose: string;
        };
        /**
         * @description The format of an imported file.
         * @enum {string}
         */
        ImportFormat: "csv" | "camt053";
        /** @description How a CSV file is read. booking_date and either amount or both debit and credit are needed. Left out means not chosen. */
        CsvMapping: {
            /**
             * @description The line of the header, from 1.
             * @example 1
             */
            header_line?: number;
            /**
             * @description A semicolon, a comma or a tab.
             * @example ;
             */
            delimiter?: string;
            /**
             * @description YYYY-MM-DD, DD.MM.YYYY, DD.MM.YY, DD/MM/YYYY or MM/DD/YYYY.
             * @example DD.MM.YYYY
             */
            date_format?: string;
            /**
             * @description A comma or a point.
             * @example ,
             */
            decimal_separator?: string;
            /**
             * @description The column of the booking date.
             * @example Booking date
             */
            booking_date?: string;
            /**
             * @description The column of the value date.
             * @example Value date
             */
            value_date?: string;
            /**
             * @description The column of the signed amount.
             * @example Amount
             */
            amount?: string;
            /**
             * @description The column that says whether an amount is spent or received.
             * @example Direction
             */
            direction?: string;
            /**
             * @description The column of spent amounts.
             * @example Debit
             */
            debit?: string;
            /**
             * @description The column of received amounts.
             * @example Credit
             */
            credit?: string;
            /**
             * @description The column of the currency.
             * @example Currency
             */
            currency?: string;
            /**
             * @description The column of the other side.
             * @example Payee
             */
            counterparty_name?: string;
            /**
             * @description The column of its IBAN.
             * @example IBAN
             */
            counterparty_iban?: string;
            /**
             * @description The column of the purpose.
             * @example Purpose
             */
            purpose?: string;
        };
        /** @description A file to look at. */
        ImportPreviewInput: {
            /**
             * Format: binary
             * @description A CAMT.053 or CSV file of at most 10 MiB.
             */
            file: string;
            /**
             * @description A CsvMapping as JSON, for a CSV file.
             * @example {}
             */
            mapping?: string;
        };
        /** @description A file to import. */
        ImportInput: {
            /**
             * Format: binary
             * @description A CAMT.053 or CSV file of at most 10 MiB.
             */
            file: string;
            /**
             * @description A CsvMapping as JSON, for a CSV file.
             * @example {}
             */
            mapping?: string;
            /**
             * @description The digest of the preview.
             * @example 4bf5122f344554c53bde2ebb8cd2b7e3
             */
            digest: string;
            /**
             * @description The row numbers of the doubtful rows to import, as a JSON list.
             * @example [3]
             */
            include?: string;
            /**
             * @description Whether the mapping is kept for this account.
             * @example true
             */
            keep_mapping?: boolean;
        };
        /** @description A row of a file. */
        ImportRow: {
            /**
             * @description The counterparty account belongs to the same area or is visible from a personal account.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * @description The line of a CSV file or the number of a CAMT entry.
             * @example 3
             */
            row: number;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
        };
        /** @description A stored transaction that a row resembles. */
        ImportStoredRow: {
            /**
             * @description The counterparty account belongs to the same area or is visible from a personal account.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
            source: components["schemas"]["TransactionSource"];
        };
        /** @description A row that may already be stored. */
        ImportDoubt: {
            row: components["schemas"]["ImportRow"];
            stored: components["schemas"]["ImportStoredRow"];
        };
        /** @description A row that cannot be read. It is never stored. */
        ImportUnreadableRow: {
            /**
             * @description The line of the file.
             * @example 12
             */
            line: number;
            /**
             * @description The field that cannot be read, or quote when a quotation mark out of place breaks the line.
             * @example booking_date
             */
            field: string;
        };
        /** @description How many rows of each state the file has. */
        ImportCounts: {
            /**
             * @description Not stored yet.
             * @example 10
             */
            new: number;
            /**
             * @description Already imported.
             * @example 0
             */
            known: number;
            /**
             * @description Like a stored row.
             * @example 1
             */
            doubtful: number;
            /**
             * @description Cannot be read.
             * @example 1
             */
            unreadable: number;
        };
        /** @description What a file would add. */
        ImportPreview: {
            format: components["schemas"]["ImportFormat"];
            /** @description The header names of a CSV file. */
            columns: string[];
            /** @description The mapping that was used, or null for CAMT. */
            mapping: components["schemas"]["CsvMapping"] | null;
            /**
             * @description Whether the file can be imported with this mapping.
             * @example true
             */
            mapping_complete: boolean;
            counts: components["schemas"]["ImportCounts"];
            /** @description The first 20 new rows. */
            sample: components["schemas"]["ImportRow"][];
            /** @description Every doubtful row. */
            doubtful: components["schemas"]["ImportDoubt"][];
            /** @description The first 50 unreadable rows. */
            unreadable: components["schemas"]["ImportUnreadableRow"][];
            /**
             * @description Names what was shown. The import sends it back.
             * @example 4bf5122f344554c53bde2ebb8cd2b7e3
             */
            digest: string;
        };
        /** @description One import of a file. */
        Import: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: date-time
             * @description When it was imported.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            format: components["schemas"]["ImportFormat"];
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
            /**
             * @description The first booking date.
             * @example 2026-01-01
             */
            first_date: string | null;
            /**
             * @description The last booking date.
             * @example 2026-01-31
             */
            last_date: string | null;
        };
        /** @description A page of Import entries. */
        ImportList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Import"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description What an import stored. */
        ImportResult: {
            /**
             * Format: uuid
             * @description The import, or null when no row was stored.
             * @example 01970000-0000-7000-8000-000000000001
             */
            import_id: string | null;
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
        };
        /** @description The person. */
        ExportPerson: {
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
            /**
             * @description The name the household sees.
             * @example Alex
             */
            name: string;
            /**
             * @description The display name of the profile, null without one.
             * @example Alex
             */
            display_name: string | null;
            /**
             * @description The profile picture as a JPEG in base64, null without one.
             * @example /9j/4AAQ
             */
            picture: string | null;
        };
        /** @description The household of the person. */
        ExportHousehold: {
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
            /** @description Entries without sign-in and their registered IBANs. */
            people?: components["schemas"]["HouseholdPerson"][];
            /** @description Allocations for entries without sign-in. */
            person_shares?: components["schemas"]["AllocationChoice"][];
            /** @description Household rules with an explicit target. */
            rules?: components["schemas"]["CategoryRule"][];
            /** @description Monthly contribution schedules for the household. */
            contributions?: components["schemas"]["SavedIncome"][];
            /** @description IBANs explicitly registered for members who joined later. */
            registrations?: components["schemas"]["MemberRegistration"][];
        };
        /** @description A household registration. No inferred private data. */
        MemberRegistration: {
            /**
             * Format: uuid
             * @description The linked member.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id: string;
            /**
             * @description The registered account number.
             * @example DE89370400440532013000
             */
            iban: string;
        };
        /** @description A bank connection without its session. */
        ExportConnection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The bank.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country.
             * @example DE
             */
            bank_country: string;
            state: components["schemas"]["ConnectionState"];
            /**
             * Format: date-time
             * @description When the consent ends.
             * @example 2026-01-15T08:00:00Z
             */
            consent_expires_at: string | null;
            /**
             * Format: date-time
             * @description The last sync.
             * @example 2026-01-15T08:00:00Z
             */
            last_synced_at: string | null;
        };
        /** @description A transaction of a managed account. */
        ExportTransaction: {
            /**
             * @description The EUR valuation lacks an eligible rate.
             * @example true
             */
            missing_rate?: boolean;
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The code of the bank.
             * @example PMNT
             */
            bank_code: string;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string;
            source: components["schemas"]["TransactionSource"];
            /**
             * @description The key of a category of the starting set, or null for an own one and for Unsorted.
             * @example living.groceries
             */
            category_key: string | null;
            /**
             * @description The name a person gave the category, or null.
             * @example Garden
             */
            category_name: string | null;
            /** @description How the category came about, or null when nothing sorted it. */
            category_source: components["schemas"]["CategorySource"] | null;
            /**
             * @description The key of a suggested category of the starting set, or null.
             * @example living.groceries
             */
            suggested_category_key: string | null;
            /**
             * @description The name a person gave the suggested category, or null.
             * @example Garden
             */
            suggested_category_name: string | null;
            /** @description Who suggested it, or null without a waiting suggestion. */
            suggestion_source: components["schemas"]["SuggestionSource"] | null;
        };
        /** @description An import, also an undone one. */
        ExportImport: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: date-time
             * @description When it was imported.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            format: components["schemas"]["ImportFormat"];
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
            /**
             * @description The first booking date.
             * @example 2026-01-01
             */
            first_date: string | null;
            /**
             * @description The last booking date.
             * @example 2026-01-31
             */
            last_date: string | null;
            /**
             * Format: date-time
             * @description When it was undone.
             * @example 2026-01-15T08:00:00Z
             */
            undone_at: string | null;
        };
        /**
         * @description Use custom with both interval_count and interval_unit, for example 6 and month. Omit both fields for legacy schedules.
         * @enum {string}
         */
        ContractInterval: "monthly" | "quarterly" | "yearly" | "custom";
        /**
         * @description The unit of a notice period.
         * @enum {string}
         */
        NoticeUnit: "day" | "week" | "month";
        /**
         * @description Whose contracts are summed up.
         * @enum {string}
         */
        ContractScope: "person" | "household";
        /** @description An amount in force from one day until the following change. */
        IncomeChange: {
            /**
             * @description First day with this amount.
             * @example 2026-07-01
             */
            effective_on: string;
            /**
             * @description Positive decimal amount.
             * @example 2000.00
             */
            amount: string;
            /**
             * @description Amount for the selected view in a recurring report. The editable amount remains in amount.
             * @example 1000.00
             */
            readonly scoped_amount?: string;
        };
        /** @description One scheduled receipt or cost for this view. */
        ForecastPayment: {
            /**
             * @description Due less often than monthly under the terms on this date.
             * @example true
             */
            infrequent?: boolean;
            /**
             * @description Name of the entry.
             * @example Salary
             */
            name: string;
            /**
             * @description Original due date.
             * @example 2026-06-30
             */
            due_on: string;
            /**
             * @description Positive amount for this view.
             * @example 1000.00
             */
            amount: string;
            /**
             * @description True for a receipt, false for a cost.
             * @example true
             */
            income: boolean;
        };
        /** @description A positive receipt. Set suggestion_id on creation to confirm an estimate. Bounds and amount changes may be at most 20 years ahead. Each income allows 2000 changes including switches. A space allows 24000 changes across income and contracts. */
        IncomeInput: {
            /**
             * @description First eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2026-01-01
             */
            starts_on?: string;
            /**
             * @description Last eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2027-01-01
             */
            ends_on?: string;
            /** @description Changes by effective date. Omitted dates keep their terms. */
            amount_changes?: components["schemas"]["IncomeChange"][];
            /**
             * Format: uuid
             * @description An entry without sign-in. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * Format: uuid
             * @description A signed-in member. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description Saved category of the record.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * @description Clear the saved category. Otherwise omitting category_id preserves it.
             * @example true
             */
            clear_category?: boolean;
            /**
             * Format: uuid
             * @description On creation link this booking in the same operation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id?: string;
            /**
             * Format: uuid
             * @description The receiving account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Required for custom intervals only.
             * @example 6
             */
            interval_count?: number;
            /**
             * @description Required for custom intervals only.
             * @example week
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description Name to match.
             * @example Employer
             */
            counterparty_name: string;
            /**
             * @description IBAN to match, if known.
             * @example
             */
            counterparty_iban: string;
            /**
             * @description Name of the income.
             * @example Salary
             */
            name: string;
            /**
             * @description UTC calendar date.
             * @example 2026-06-30
             */
            next_due_on: string;
            /**
             * Format: uuid
             * @description Latest receipt of the estimate.
             * @example 01970000-0000-7000-8000-000000000001
             */
            suggestion_id?: string;
        };
        /** @description Original series kept for matching after edits. */
        IncomeMatch: {
            /**
             * Format: uuid
             * @description The receiving account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Required for custom intervals only.
             * @example 6
             */
            interval_count?: number;
            /**
             * @description Required for custom intervals only.
             * @example week
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description Name to match.
             * @example Employer
             */
            counterparty_name: string;
            /**
             * @description IBAN to match, if known.
             * @example
             */
            counterparty_iban: string;
            /**
             * Format: uuid
             * @description Match identifier.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description UTC calendar date.
             * @example 2026-06-30
             */
            last_received_on: string;
        };
        /** @description Original entries before following bookings. */
        SavedIncome: {
            /**
             * @description First eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2026-01-01
             */
            starts_on?: string;
            /**
             * @description Last eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2027-01-01
             */
            ends_on?: string;
            /** @description Changes by effective date. Omitted dates keep their terms. */
            amount_changes?: components["schemas"]["IncomeChange"][];
            /**
             * Format: uuid
             * @description An entry without sign-in. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * Format: uuid
             * @description A signed-in member. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description Saved category of the record.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * Format: uuid
             * @description The receiving account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Required for custom intervals only.
             * @example 6
             */
            interval_count?: number;
            /**
             * @description Required for custom intervals only.
             * @example week
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description Name to match.
             * @example Employer
             */
            counterparty_name: string;
            /**
             * @description IBAN to match, if known.
             * @example
             */
            counterparty_iban: string;
            /**
             * @description Name of the income.
             * @example Salary
             */
            name: string;
            /**
             * @description UTC calendar date.
             * @example 2026-06-30
             */
            next_due_on: string;
            /**
             * Format: uuid
             * @description Saved income.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            original?: components["schemas"]["IncomeMatch"];
        };
        /** @description An explicit choice replaces the account default. */
        AccountChoice: {
            /**
             * Format: uuid
             * @description A visible account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Count this account.
             * @example true
             */
            included: boolean;
        };
        /**
         * @example {
         *       "revision": 0,
         *       "selected": "kind",
         *       "sort": "name",
         *       "arrangements": []
         *     }
         */
        AccountArrangements: {
            /** Format: int64 */
            revision: number;
            /** @description kind, bank, space or the UUID of a saved arrangement. */
            selected: string;
            /** @enum {string} */
            sort: "name" | "amount" | "manual";
            arrangements: components["schemas"]["AccountArrangement"][];
        };
        AccountArrangement: {
            /** Format: uuid */
            id: string;
            name: string;
            groups: components["schemas"]["AccountGroup"][];
            unsorted: components["schemas"]["AccountPlacements"];
        };
        AccountGroup: {
            /** Format: uuid */
            id: string;
            name: string;
            /** @enum {string} */
            bucket?: "daily" | "savings" | "investments" | "loans" | "other";
            accounts: components["schemas"]["AccountPlacements"];
        };
        AccountPlacements: string[];
        /** @description The saved choice and both personal calculations for the signed-in member. */
        HouseholdCountingPreview: {
            /** @description At least one balance or monthly amount lacks a rate in the EUR comparison. */
            missing_rate?: boolean;
            /**
             * @description The effective personal choice.
             * @example share
             * @enum {string}
             */
            mode: "share" | "contributions";
            /** @description Personal figures including shares of household accounts. */
            share: components["schemas"]["HouseholdFigures"][];
            /** @description Personal figures counting payments to the household. */
            contributions: components["schemas"]["HouseholdFigures"][];
        };
        /** @description Current balances and recurring totals in one currency. */
        HouseholdFigures: {
            /**
             * @description Monthly fixed costs from contributions or shared contracts in this currency.
             * @example 800.00
             */
            household_fixed?: string;
            monthly: components["schemas"]["RecurringTotal"];
            /**
             * @description Assets less debts, absent when a balance is missing.
             * @example 123.45
             */
            net_worth: string | null;
        };
        /** @description How the signed-in person counts household activity. */
        HouseholdCounting: {
            /**
             * @description Count shares of household bookings or the person's own contributions.
             * @example share
             * @enum {string}
             */
            mode: "share" | "contributions";
        };
        /** @description How a person counts, and the accounts of the available money. New liquid accounts count unless linked to a goal. */
        OverviewSettings: {
            /**
             * @description salary counts the overview, statistics and budgets from one salary to the next and ends the available money before the next receipt. month_end counts calendar months. Without a usable salary, calendar months apply.
             * @example month_end
             * @enum {string}
             */
            horizon: "month_end" | "salary";
            /**
             * Format: uuid
             * @description Visible saved income.
             * @example 01970000-0000-7000-8000-000000000001
             */
            salary_income_id?: string;
            /**
             * @description Count income, contracts and savings still to come. On when never set. A change without it keeps the stored value.
             * @example true
             */
            include_open?: boolean;
            /** @description Only overrides. */
            choices: components["schemas"]["AccountChoice"][];
        };
        /** @description An active cost or receipt. Amounts include the selected share. */
        RecurringRow: {
            /**
             * @description Decimal monthly in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            monthly_eur?: string;
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * Format: uuid
             * @description Receiving household account for a contribution in the personal report.
             * @example 01970000-0000-7000-8000-000000000003
             */
            household_destination_id?: string;
            /**
             * @description Personal part of the payment.
             * @example 50.00
             */
            my_amount?: string;
            /**
             * @description Matching bookings behind a suggestion.
             * @example 3
             */
            charges?: number;
            /**
             * @description Cost or receipt.
             * @example cost
             * @enum {string}
             */
            direction?: "cost" | "income";
            /**
             * @description Date of the latest matching booking.
             * @example 2026-01-01
             */
            last_booking_on?: string;
            /**
             * @description Latest overdue date without a matching booking.
             * @example 2026-01-01
             */
            missing_on?: string;
            /**
             * @description First eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2026-01-01
             */
            starts_on?: string;
            /**
             * @description Last eligible day, inclusive. Omit to keep, empty to clear.
             * @example 2027-01-01
             */
            ends_on?: string;
            /** @description Changes by effective date. Omitted dates keep their terms. */
            amount_changes?: components["schemas"]["IncomeChange"][];
            /**
             * Format: uuid
             * @description An entry without sign-in. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * Format: uuid
             * @description A signed-in member. Only for monthly household contributions. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * @description Original due date of a saved receipt. Keep this date when editing to preserve the schedule.
             * @example 2026-01-31
             */
            first_due_on?: string;
            /**
             * @description A contribution is still unpaid after its due date.
             * @example true
             */
            late?: boolean;
            /**
             * @description Unpaid contribution for this month in full.
             * @example 100.00
             */
            outstanding?: string;
            /**
             * @description Unpaid contributions from earlier months.
             * @example 50.00
             */
            arrears?: string;
            /**
             * Format: uuid
             * @description The category before any fallback to the last payment.
             * @example 01970000-0000-7000-8000-000000000001
             */
            saved_category_id?: string;
            /**
             * @description Full amount before applying a share, for editing.
             * @example 120.00
             */
            full_amount: string;
            /**
             * Format: uuid
             * @description The receiving account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Required for custom intervals only.
             * @example 6
             */
            interval_count?: number;
            /**
             * @description Required for custom intervals only.
             * @example week
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description Name to match.
             * @example Employer
             */
            counterparty_name: string;
            /**
             * @description IBAN to match, if known.
             * @example
             */
            counterparty_iban: string;
            /**
             * @description Name of the income.
             * @example Salary
             */
            name: string;
            /**
             * @description UTC calendar date.
             * @example 2026-06-30
             */
            next_due_on: string;
            /**
             * Format: uuid
             * @description Contract, saved income or last receipt.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Account name.
             * @example Cash
             */
            account: string;
            /**
             * Format: uuid
             * @description Latest booking category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * @description Latest category name, empty if unsorted.
             * @example Rent
             */
            category: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            monthly: string;
            /**
             * @description Pending detection.
             * @example true
             */
            estimate: boolean;
            /**
             * @description Saving within outflows.
             * @example true
             */
            saving: boolean;
        };
        /** @description Occurrence and monthly totals in one currency for one cadence. */
        RecurringGroup: {
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Required for custom intervals only.
             * @example 6
             */
            interval_count?: number;
            /**
             * @description Required for custom intervals only.
             * @example week
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Costs precede income.
             * @example cost
             * @enum {string}
             */
            direction: "cost" | "income";
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            amount: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            monthly: string;
            /** @description Rows in the selected order. */
            items: components["schemas"]["RecurringRow"][];
        };
        /** @description Monthly averages rounded half away from zero before summing. Weekly schedules use 52 weeks per year. */
        RecurringTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            income: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            fixed: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            savings: string;
            /**
             * @description Decimal amount in the currency of this row.
             * @example 120.00
             */
            remaining: string;
        };
        /** @description Active schedules and dismissed receipts. */
        RecurringReport: {
            /**
             * @description The EUR valuation lacks an eligible rate.
             * @example true
             */
            missing_rate?: boolean;
            /** @description Monthly totals excluding estimates across both directions. */
            confirmed?: components["schemas"]["RecurringTotal"][];
            /** @description Contracts in this page scope that have no remaining installments before expiry. */
            paid_up_contract_ids?: string[];
            /** @description Rows in page order when requested. */
            rows?: components["schemas"]["RecurringRow"][];
            /** @description Only populated groups. */
            groups: components["schemas"]["RecurringGroup"][];
            /** @description Income less costs and savings by currency. */
            totals: components["schemas"]["RecurringTotal"][];
            /** @description Suggestions available to restore. */
            dismissed: components["schemas"]["IncomeMatch"][];
        };
        /** @description Booked income less spending and net savings in one currency. */
        OverviewMonth: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description What came in.
             * @example 2500.00
             */
            income: string;
            /**
             * @description What was spent.
             * @example 1800.00
             */
            spending: string;
            /**
             * @description Booked to savings categories. A payout reduces it.
             * @example 200.00
             */
            saved: string;
            /**
             * @description Income minus spending minus net savings.
             * @example 716.60
             */
            remainder: string;
            /**
             * @description Income still to come until the end of the period, estimates included. Absent when nothing open counts.
             * @example 65.00
             */
            income_open?: string;
            /**
             * @description How many payments income_open holds.
             * @example 1
             */
            income_open_count?: number;
            /**
             * @description Contracts still to come until the end of the period, overdue ones included. Absent when nothing open counts.
             * @example 1018.50
             */
            costs_open?: string;
            /**
             * @description How many payments costs_open holds.
             * @example 6
             */
            costs_open_count?: number;
            /**
             * @description Planned savings until the end of the period. Absent when nothing open counts.
             * @example 100.00
             */
            saving_open?: string;
            /**
             * @description saved plus saving_open.
             * @example 300.00
             */
            saving_total?: string;
            /**
             * @description Income and income_open minus spending, costs_open and saving_total, each rounded to cents. Absent when a payment has no rate.
             * @example 842.10
             */
            left?: string;
            /**
             * @description left per remaining day, cut to cents. Absent in a past or late period and when nothing is left.
             * @example 42.10
             */
            per_day?: string;
            /**
             * @description A payment or every booking lacks a rate, so left is absent.
             * @example true
             */
            missing_rate?: boolean;
            /** @description Spending by main category for the same month and accounts. */
            categories: components["schemas"]["StatisticsSubcategory"][];
        };
        /** @description The days that a report covers, and the month name that stands for them. */
        ReportPeriod: {
            /**
             * @description salary counts from one salary to the next. Calendar months before the first known salary are part of it.
             * @example salary
             * @enum {string}
             */
            kind: "month" | "salary";
            /**
             * @description The name of this period.
             * @example 2027-01
             */
            month: string;
            /**
             * @description The name of the running period. It can be one month ahead of the calendar.
             * @example 2027-01
             */
            running_month: string;
            /**
             * @description First day, included.
             * @example 2026-12-28
             */
            from: string;
            /**
             * @description Last day, included. The day before the next salary for the running period, today when that salary is late.
             * @example 2027-01-27
             */
            to: string;
            /**
             * @description The person counts by salary, but no usable salary is known, so calendar months apply.
             * @example false
             */
            fallback: boolean;
            /**
             * @description This is the running period, and its next salary is due but not booked.
             * @example false
             */
            late: boolean;
            /**
             * @description Days until the end with today. Absent in a past or late period.
             * @example 20
             */
            days_left?: number;
        };
        /** @description The periods a person can choose between. */
        PeriodChoices: {
            /**
             * @description First day of the running calendar month.
             * @example 2027-01-01
             */
            from: string;
            /**
             * @description Last day of the running calendar month.
             * @example 2027-01-31
             */
            to: string;
            /** @description Monthly income with a share above zero, largest amount in euros first, income without a rate last. The first one is the suggestion. */
            salaries: components["schemas"]["SalaryChoice"][];
        };
        /** @description Income that can start a period. */
        SalaryChoice: {
            /**
             * Format: uuid
             * @description The recurring income.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Example Ltd
             */
            name: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Amount of the last booking. Absent without one.
             * @example 2900.00
             */
            amount?: string;
            /**
             * @description Day of the last booking. Absent without one.
             * @example 2026-12-28
             */
            received_on?: string;
            /**
             * @description First day of the running period with this income. Absent when it starts no period.
             * @example 2026-12-28
             */
            from?: string;
            /**
             * @description Last day of the running period with this income. Absent when it starts no period.
             * @example 2027-01-27
             */
            to?: string;
        };
        /** @description Booked figures of a month or period with what is left of it, and the available money of the chosen accounts through the cutoff. */
        MoneyOverview: {
            period?: components["schemas"]["ReportPeriod"];
            /** @description The payments behind income_open, costs_open and saving_open, by due date. Only with period. */
            open?: components["schemas"]["OverviewLine"][];
            period_choices?: components["schemas"]["PeriodChoices"];
            /**
             * @description Number of distinct counted bookings in the selected month or period without a valuation in EUR reporting.
             * @example 1
             */
            excluded_bookings?: number;
            /** @description Booked amounts by currency in the requested month and view. Excludes pending entries and transfers. Repayments reduce the original purchase before filtering. */
            monthly?: components["schemas"]["OverviewMonth"][];
            /** @description The four latest counted bookings in the requested month, view and account. */
            recent?: components["schemas"]["StatisticsTransaction"][];
            /** @description Up to four open payments and receipts from today through the next year for the requested view and account. */
            next?: components["schemas"]["OverviewLine"][];
            /** @description Default inclusion of each visible account before individual choices. */
            defaults: components["schemas"]["AccountChoice"][];
            /** @description Personal occurrences still due this UTC month regardless of the horizon and account choices. */
            upcoming: components["schemas"]["OverviewLine"][];
            /**
             * @description A selected salary was unavailable.
             * @example true
             */
            fallback: boolean;
            settings: components["schemas"]["OverviewSettings"];
            /**
             * @description Last day included.
             * @example 2026-06-30
             */
            cutoff: string;
            /** @description One breakdown per selected currency, or one combined breakdown in EUR reporting. Missing rates withhold the remainder. */
            currencies: components["schemas"]["OverviewCurrency"][];
        };
        /** @description Balances plus income less costs and savings. */
        OverviewCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Exact decimal sum of the lines with amounts. Absent when unavailable.
             * @example 850.00
             */
            remaining?: string;
            /** @description Personal shares rounded to cents. */
            lines: components["schemas"]["OverviewLine"][];
        };
        /** @description A balance, occurrence or excluded account. */
        OverviewLine: {
            /**
             * @description Signed decimal before conversion, for foreign lines in EUR reporting.
             * @example -45.00
             */
            original_amount?: string;
            /**
             * @description Currency of the original line before conversion.
             * @example USD
             */
            original_currency?: string;
            /**
             * @description The balance or occurrence has no eligible quote. Its EUR amount is absent.
             * @example true
             */
            missing_rate?: boolean;
            /**
             * Format: uuid
             * @description Contract or income for this occurrence.
             * @example 01970000-0000-7000-8000-000000000001
             */
            target_id?: string;
            /**
             * @description A contribution is still unpaid after its due date.
             * @example true
             */
            late?: boolean;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * Format: uuid
             * @description Visible account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Account or recurring item.
             * @example Rent
             */
            name: string;
            /**
             * @description Estimates are unconfirmed receipts.
             * @enum {string}
             */
            kind: "balance" | "payment" | "saving" | "estimate" | "income" | "unknown_source" | "expired" | "disconnected" | "never_synced" | "stale" | "incomplete" | "missing";
            /**
             * @description Signed decimal contribution, absent for unavailable balances.
             * @example -450.00
             */
            amount?: string;
            /**
             * @description UTC due date of an occurrence.
             * @example 2026-06-15
             */
            due?: string;
            /**
             * Format: uuid
             * @description Saved category of the contract or income, else the one of its latest booking. Only with `period=own`.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
        };
        /** @description A contract. The counterparty may be empty: then no payment is recognized and the due date moves by the calendar. */
        ContractInput: {
            /**
             * Format: uuid
             * @description Saved category of the record.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * @description Clear the saved category. Otherwise omitting category_id preserves it.
             * @example true
             */
            clear_category?: boolean;
            /**
             * Format: uuid
             * @description On creation link this booking in the same operation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id?: string;
            /**
             * Format: uuid
             * @description On an edit moving a contract with documents to another manager, the current manager must confirm the new manager after reviewing the disclosure warning.
             * @example 01970000-0000-7000-8000-000000000001
             */
            document_recipient_id?: string;
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The amount of one payment, above zero.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The next due date, at most 10 years in the past. The payments are followed from it.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count?: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit?: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on?: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months?: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
        };
        /** @description A contract with its current amount and due date. */
        Contract: {
            /**
             * @description Next term boundary of an automatically renewing contract.
             * @example 2027-01-31
             */
            renews_on?: string;
            /**
             * Format: uuid
             * @description Saved category or category of the latest payment.
             * @example 01970000-0000-7000-8000-000000000001
             */
            effective_category_id?: string;
            /**
             * @description Latest overdue date without a matching booking.
             * @example 2026-01-01
             */
            missing_on?: string;
            /**
             * Format: uuid
             * @description Saved category of the record.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The current amount of one payment.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The next due date.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The own part of one payment.
             * @example 6.50
             */
            my_amount: string;
            /**
             * @description The day of the last payment that was recognized, or null.
             * @example 2026-01-15
             */
            last_charge_on: string | null;
            /**
             * @description The latest day to give notice, or null without end date or notice period.
             * @example 2026-01-15
             */
            cancel_by: string | null;
            /**
             * @description The end date is over and the contract does not renew itself.
             * @example false
             */
            ended: boolean;
        };
        /** @description A page of Contract entries. */
        ContractList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Contract"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A file kept at a contract. */
        ContractDocument: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name of the file.
             * @example contract.pdf
             */
            name: string;
            /**
             * @description The type, told from the content.
             * @example application/pdf
             * @enum {string}
             */
            content_type: "application/pdf" | "image/jpeg" | "image/png";
            /**
             * @description The size.
             * @example 12345
             */
            size_bytes: number;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A page of ContractDocument entries. */
        ContractDocumentList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ContractDocument"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A document to add. */
        ContractDocumentInput: {
            /**
             * Format: binary
             * @description A PDF, JPEG or PNG file of at most 10 MiB.
             */
            file: string;
        };
        /** @description Documents that go with a deletion. */
        ContractDocumentCount: {
            /**
             * @description Opaque identifier of the exact set of affected files.
             * @example 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
             */
            document_set?: string;
            /**
             * @description The contract documents, whoever added them.
             * @example 1
             */
            documents: number;
        };
        /** @description The name of a contract document. The file is downloaded from its contract. */
        ExportContractDocument: {
            /**
             * @description The name of the file.
             * @example contract.pdf
             */
            name: string;
            /**
             * @description The type.
             * @example application/pdf
             */
            content_type: string;
            /**
             * @description The size.
             * @example 12345
             */
            size_bytes: number;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A recurring payment that is no contract yet. */
        ContractSuggestion: {
            /**
             * Format: uuid
             * @description Category of the last matching booking.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * Format: uuid
             * @description The id of its latest transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The name of the counterparty, else its IBAN, cut to 100 characters.
             * @example Streaming Ltd
             */
            name: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount of the latest payment.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The number of payments.
             * @example 3
             */
            charges: number;
            /**
             * @description The day of the latest payment.
             * @example 2026-01-15
             */
            last_charge_on: string;
            /**
             * @description The expected day of the next one.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description A yearly series that rests on two payments only.
             * @example false
             */
            unconfirmed: boolean;
            /**
             * @description The category of the latest payment is one of saving.
             * @example false
             */
            saving: boolean;
        };
        /** @description A page of ContractSuggestion entries. */
        ContractSuggestionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ContractSuggestion"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A rejected suggestion. */
        ContractRejection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that paid.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount when it was rejected.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The day of the latest payment when it was rejected.
             * @example 2026-01-15
             */
            last_charge_on: string;
        };
        /** @description A page of ContractRejection entries. */
        ContractRejectionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ContractRejection"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The sums of one currency. */
        ContractTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The fixed costs per month.
             * @example 12.99
             */
            fixed_per_month: string;
            /**
             * @description The fixed costs per year.
             * @example 155.88
             */
            fixed_per_year: string;
            /**
             * @description The contracts marked as saving, per month.
             * @example 50.00
             */
            saving_per_month: string;
            /**
             * @description The same per year.
             * @example 600.00
             */
            saving_per_year: string;
            /**
             * @description The payments expected until the end of the month, savings included.
             * @example 62.99
             */
            expected: string;
        };
        /** @description A payment expected until the end of the month. */
        ContractExpected: {
            /**
             * Format: uuid
             * @description The contract.
             * @example 01970000-0000-7000-8000-000000000001
             */
            contract_id: string;
            /**
             * @description Its name.
             * @example Streaming
             */
            name: string;
            /**
             * @description The due date.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * @description The amount that counts.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Saved and not spent.
             * @example false
             */
            saving: boolean;
        };
        /** @description Fixed costs and expected payments. */
        ContractSummary: {
            /** @description A planned contribution lacks a rate in EUR reporting. */
            missing_rate?: boolean;
            /**
             * @description The last day of the month.
             * @example 2026-01-15
             */
            until: string;
            /** @description The sums per currency. */
            totals: components["schemas"]["ContractTotal"][];
            /** @description The expected payments, by date. */
            expected: components["schemas"]["ContractExpected"][];
        };
        /** @description A stored contract. The amount and the due date are the ones that were entered. */
        ExportContract: {
            /**
             * Format: uuid
             * @description Saved category of the record.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The stored amount.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The stored due date.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /** @description The documents kept at the contract, without the files. */
            documents: components["schemas"]["ExportContractDocument"][];
        };
        /** @description A rejected suggestion. */
        ExportContractRejection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount when it was rejected.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The day of the latest payment when it was rejected.
             * @example 2026-01-15
             */
            last_charge_on: string;
        };
        /** @description A complete value of a depot on a day. */
        ExportDepotValuation: {
            /**
             * @description The day.
             * @example 2026-01-15
             */
            as_of: string;
            /**
             * @description Its currency.
             * @example EUR
             */
            currency: string;
            /**
             * @description The value.
             * @example 1234.56
             */
            amount: string;
            /**
             * Format: date-time
             * @description When Cashflut read it.
             * @example 2026-01-15T08:00:00Z
             */
            fetched_at: string;
            /**
             * Format: date-time
             * @description When Parqet read the broker.
             * @example 2026-01-15T08:00:00Z
             */
            broker_read_at: string | null;
            /**
             * Format: date-time
             * @description The oldest price in it.
             * @example 2026-01-15T08:00:00Z
             */
            quoted_at: string | null;
            /** @description The positions. */
            positions: components["schemas"]["DepotPosition"][];
        };
        /** @description A depot connection without its access. */
        ExportDepotConnection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            provider: components["schemas"]["DepotProvider"];
            /**
             * @description The client id.
             * @example 0196f3c2
             */
            client_id: string;
            state: components["schemas"]["DepotConnectionState"];
            /**
             * Format: date-time
             * @description The latest complete read.
             * @example 2026-01-15T08:00:00Z
             */
            last_success_at: string | null;
            /** @description The accounts that take their value from it. */
            links: components["schemas"]["DepotLink"][];
        };
        /** @description A managed account with its rows. */
        ExportAccount: {
            /** @description Saved income. */
            recurring_incomes?: components["schemas"]["SavedIncome"][];
            /** @description Dismissed income. */
            income_rejections?: components["schemas"]["IncomeMatch"][];
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name.
             * @example Cash box
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN.
             * @example DE89370400440532013000
             */
            iban: string | null;
            space: components["schemas"]["SpaceRef"];
            /** @description Every stored balance. */
            balances: components["schemas"]["ExportBalance"][];
            /** @description Every transaction. */
            transactions: components["schemas"]["ExportTransaction"][];
            /** @description Every import. */
            imports: components["schemas"]["ExportImport"][];
            /** @description The kept CSV mapping, or null. */
            csv_mapping: components["schemas"]["CsvMapping"] | null;
            /** @description The stored contracts. */
            contracts: components["schemas"]["ExportContract"][];
            /** @description The rejected suggestions. */
            contract_rejections: components["schemas"]["ExportContractRejection"][];
            /** @description Every complete value read from a depot. */
            depot_valuations?: components["schemas"]["ExportDepotValuation"][];
            /** @description The bank or broker, or null. */
            institution: components["schemas"]["Institution"] | null;
            /** @description The stored interest terms of every kind. */
            interest_terms: components["schemas"]["ExportInterestTerm"][];
        };
        /** @description Estimate for EUR payments. Enter the unused allowance manually for the current year. */
        InterestTaxSettings: {
            /**
             * @description Estimate tax on future payments.
             * @example false
             */
            enabled: boolean;
            /**
             * @description Combined percentage from 0 to 100 with up to four decimal places.
             * @example 26.375
             */
            rate: string;
            /**
             * @description Annual EUR allowance to the cent.
             * @example 1000
             */
            annual_allowance: string;
            /**
             * @description Unused EUR allowance to the cent, at most the annual allowance.
             * @example 100
             */
            remaining_allowance: string;
            /**
             * @description Calendar year of the remainder. Writes require the current year.
             * @example 2026
             */
            remaining_year: number;
        };
        /** @description Stored values without a year reset. */
        ExportInterestTaxSettings: {
            /**
             * @description Space identifier.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            settings: components["schemas"]["InterestTaxSettings"];
        };
        /** @description EUR payments from tomorrow through 31 December. */
        InterestPayoutEstimate: {
            /**
             * @description Personal share or whole household.
             * @example personal
             */
            scope: string;
            /**
             * @description Gross interest.
             * @example 60.00
             */
            gross: string;
            /**
             * @description Estimated tax.
             * @example 12.00
             */
            tax: string;
            /**
             * @description Interest after estimated tax.
             * @example 48.00
             */
            net: string;
        };
        /**
         * @description The account kind of a stored interest term.
         * @enum {string}
         */
        InterestKind: "savings" | "fixed_term";
        /**
         * @description When interest is paid.
         * @enum {string}
         */
        InterestPayout: "monthly" | "quarterly" | "yearly" | "at_end";
        /** @description One stored interest rate term. */
        InterestTerm: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description First day of the rate, or start of the fixed-term deposit.
             * @example 2027-01-01
             */
            valid_from: string;
            /**
             * @description Interest rate in percent per year.
             * @example 2.00
             */
            rate: string;
            payout: components["schemas"]["InterestPayout"];
            /**
             * @description Last day of a savings offer, or the day a fixed-term deposit ends.
             * @example 2027-06-30
             */
            ends_on: string | null;
            /**
             * @description Amount up to which the rate applies on a savings account, or null.
             * @example 50000.00
             */
            amount_limit: string | null;
            /**
             * @description Rate above the limit and after an offer ends on a savings account, or null.
             * @example 1.00
             */
            base_rate: string | null;
        };
        /** @description Fields of an interest rate term. */
        InterestTermInput: {
            /**
             * @description First day of the rate, or start of the fixed-term deposit.
             * @example 2027-01-01
             */
            valid_from: string;
            /**
             * @description Interest rate in percent per year.
             * @example 2.00
             */
            rate: string;
            payout: components["schemas"]["InterestPayout"];
            /**
             * @description Last day of a savings offer, or the day a fixed-term deposit ends.
             * @example 2027-06-30
             */
            ends_on?: string | null;
            /**
             * @description Amount up to which the rate applies on a savings account, or null.
             * @example 50000.00
             */
            amount_limit?: string | null;
            /**
             * @description Rate above the limit and after an offer ends on a savings account, or null.
             * @example 1.00
             */
            base_rate?: string | null;
        };
        /** @description The interest rate in force today. */
        InterestCurrent: {
            /**
             * Format: uuid
             * @description The id of the term in force.
             * @example 01970000-0000-7000-8000-000000000001
             */
            term_id: string;
            /**
             * @description Rate in force today in percent per year.
             * @example 2.00
             */
            rate: string;
            payout: components["schemas"]["InterestPayout"];
            /**
             * @description First day of the rate in force.
             * @example 2027-01-01
             */
            valid_from: string;
            /**
             * @description End date of the rate in force, or null.
             * @example 2027-06-30
             */
            ends_on: string | null;
            /**
             * @description Amount up to which the rate applies, or null.
             * @example 50000.00
             */
            amount_limit: string | null;
            /**
             * @description Rate above the limit and after the end, or null.
             * @example 1.00
             */
            base_rate: string | null;
        };
        /** @description Estimated interest of the running calendar year before tax, for the whole account. */
        InterestYear: {
            /**
             * @description First day of the running calendar year with both a rate and a known balance.
             * @example 2027-01-01
             */
            from: string;
            /**
             * @description Estimated interest from the start day to today, before tax.
             * @example 49.40
             */
            earned: string;
            /**
             * @description Estimated interest from the start day to 31 December, before tax.
             * @example 200.00
             */
            expected: string;
        };
        /** @description A rate derived from booked interest and daily balances of a savings account. */
        InterestSuggestion: {
            /**
             * @description Suggested interest rate in percent per year.
             * @example 2.00
             */
            rate: string;
            payout: components["schemas"]["InterestPayout"];
            /**
             * @description Start day of the oldest period with this rate.
             * @example 2027-01-01
             */
            valid_from: string;
            /**
             * @description Number of interest payments the suggestion rests on.
             * @example 3
             */
            payments: number;
        };
        /** @description Interest terms, yearly estimate and suggestion for an account. */
        AccountInterest: {
            /** @description One entry per applicable space. */
            payouts: components["schemas"]["InterestPayoutEstimate"][];
            /** @description Stored terms for the current kind of the account, newest first. */
            terms: components["schemas"]["InterestTerm"][];
            /** @description The rate in force today, or null. */
            current: components["schemas"]["InterestCurrent"] | null;
            /** @description Estimated interest of the running calendar year before tax, or null. */
            year: components["schemas"]["InterestYear"] | null;
            /** @description Suggested rate for a savings account, or null. */
            suggestion: components["schemas"]["InterestSuggestion"] | null;
        };
        /** @description A stored interest term in the export. */
        ExportInterestTerm: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            kind: components["schemas"]["InterestKind"];
            /**
             * @description First day of the rate, or start of the fixed-term deposit.
             * @example 2027-01-01
             */
            valid_from: string;
            /**
             * @description Interest rate in percent per year.
             * @example 2.00
             */
            rate: string;
            payout: components["schemas"]["InterestPayout"];
            /**
             * @description Last day of a savings offer, or the day a fixed-term deposit ends.
             * @example 2027-06-30
             */
            ends_on: string | null;
            /**
             * @description Amount up to which the rate applies, or null.
             * @example 50000.00
             */
            amount_limit: string | null;
            /**
             * @description Rate above the limit and after an offer ends, or null.
             * @example 1.00
             */
            base_rate: string | null;
        };
        /** @description The own share of a household account. */
        ExportShare: {
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /**
         * @description The calendar month or the calendar year.
         * @enum {string}
         */
        BudgetPeriod: "monthly" | "yearly";
        /**
         * @description over: more is spent than is available. tight: the period is expected to end above it.
         * @enum {string}
         */
        BudgetState: "ok" | "tight" | "over";
        /** @description A limit for a spending category and what of it is spent in the running period. */
        Budget: {
            /**
             * @description First day of the period. Only with period.
             * @example 2026-12-28
             */
            from_day?: string;
            /**
             * @description Last day of the period, included. A yearly budget keeps calendar months, up to the running one. Only with period.
             * @example 2027-01-27
             */
            to_day?: string;
            /**
             * @description Distinct bookings excluded from EUR reporting because no quote covers their date, before pagination.
             * @example 1
             */
            excluded_bookings?: number;
            /**
             * @description The editable decimal limit before conversion, in EUR reporting.
             * @example 125.00
             */
            entered_amount?: string;
            /**
             * @description Currency of the editable limit in EUR reporting.
             * @example USD
             */
            entered_currency?: string;
            /**
             * @description No rate covers the limit. The limit and dependent figures remain native and are excluded from summaries.
             * @example true
             */
            missing_limit?: boolean;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description Its category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /** @description All categories that count. A personal budget also counts the one of the household with the same key. */
            category_ids: string[];
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
            /**
             * @description The rest of earlier months, zero without a carry over.
             * @example 20.00
             */
            carried: string;
            /**
             * @description The limit plus the carried rest.
             * @example 320.00
             */
            available: string;
            /**
             * @description What is spent in the running period. Refunds reduce it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description available minus spent, below zero when over.
             * @example 199.50
             */
            left: string;
            /**
             * @description What the period is expected to end at: spent plus the usual rest. Null without enough history.
             * @example 280.00
             */
            expected: string | null;
            state: components["schemas"]["BudgetState"];
            /**
             * @description The first month of the running period, or the month name of the running one with period.
             * @example 2026-01
             */
            from: string;
            /**
             * @description The running month.
             * @example 2026-03
             */
            to: string;
        };
        /** @description Monthly totals in one space and currency. */
        BudgetSummary: {
            /**
             * Format: uuid
             * @description Budget space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Number of budgets.
             * @example 4
             */
            count: number;
            /**
             * @description Budgets above available funds.
             * @example 1
             */
            over: number;
            /**
             * @description Limits before carryover.
             * @example 12.00
             */
            limits: string;
            /**
             * @description Limits with carryover.
             * @example 12.00
             */
            available: string;
            /**
             * @description Spending so far.
             * @example 12.00
             */
            spent: string;
            /**
             * @description Available less spending.
             * @example 12.00
             */
            remaining: string;
        };
        /** @description A page of Budget entries. */
        BudgetList: {
            period?: components["schemas"]["ReportPeriod"];
            /**
             * @description Distinct bookings excluded from EUR reporting because no quote covers their date, before pagination.
             * @example 1
             */
            excluded_bookings?: number;
            /** @description Monthly budgets across all pages by space and currency. */
            monthly?: components["schemas"]["BudgetSummary"][];
            /** @description The entries. */
            items: components["schemas"]["Budget"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A budget to add. */
        BudgetInput: {
            /**
             * Format: uuid
             * @description A spending category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
        };
        /** @description What can change of a budget. */
        BudgetUpdate: {
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
        };
        /** @description A budget with its limits. */
        ExportBudget: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description The key of a category of the starting set.
             * @example living.groceries
             */
            category_key: string | null;
            /**
             * @description The name a person gave the category.
             * @example Market
             */
            category_name: string | null;
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The first day of the first month that carries over. Null when off.
             * @example 2026-01-01
             */
            carry_over_since: string | null;
            /** @description Every limit, oldest first. */
            limits: components["schemas"]["ExportBudgetLimit"][];
        };
        /** @description A limit and the day from which it applies. */
        ExportBudgetLimit: {
            /**
             * @description The first day of the first period it applies to.
             * @example 2026-01-01
             */
            valid_from: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
        };
        /**
         * @description unlinked: the account was deleted or the goal may no longer count it. unknown: the account has no known balance. reached: saved is at least the amount. overdue: the date is before today. open: none of these.
         * @enum {string}
         */
        GoalState: "open" | "reached" | "overdue" | "unlinked" | "unknown";
        /**
         * @description enough: the goals need at most what is left per month. short: they need more.
         * @enum {string}
         */
        GoalsState: "enough" | "short";
        /** @description A savings goal to add. Exactly one of account_id and saved is set. */
        GoalInput: {
            /**
             * Format: uuid
             * @description The space it belongs to.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach, above zero.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The account whose balance is saved, or null when saved is set.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description The amount saved, entered by hand, or null when account_id is set.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description What can change of a savings goal. Exactly one of account_id and saved is set. */
        GoalUpdate: {
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach, above zero.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The account whose balance is saved, or null when saved is set.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description The amount saved, entered by hand, or null when account_id is set.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description A savings goal with what of it is saved. */
        Goal: {
            /**
             * @description The EUR valuation lacks an eligible rate.
             * @example true
             */
            missing_rate?: boolean;
            /**
             * @description Decimal estimated tax in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            estimated_tax_eur?: string;
            /**
             * @description Decimal interest in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            interest_eur?: string;
            /**
             * @description Decimal per month in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            per_month_eur?: string;
            /**
             * @description Decimal missing in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            missing_eur?: string;
            /**
             * @description Decimal saved in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            saved_eur?: string;
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * @description Whether interest includes the estimated deduction.
             * @example false
             */
            after_tax: boolean;
            /**
             * @description Estimated deduction from interest, zero before tax.
             * @example 0.00
             */
            estimated_tax: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The linked account. Null when the amount is entered by hand, and when unlinked.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description What is saved. Null when unlinked or unknown.
             * @example 600.0000
             */
            saved: string | null;
            /**
             * @description What is still to save, at least zero. Null with saved.
             * @example 900.0000
             */
            missing: string | null;
            /**
             * @description What to save per month to reach it in time, rounded up. Only for an open goal with a date, else null.
             * @example 150.00
             */
            per_month: string | null;
            /**
             * @description Expected interest up to the target date, after estimated tax when enabled. Null without a date or a rate.
             * @example 99.59
             */
            interest: string | null;
            state: components["schemas"]["GoalState"];
        };
        /** @description A page of Goal entries. */
        GoalList: {
            /** @description The entries. */
            items: components["schemas"]["Goal"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The forecast of the liquid money of a view. */
        Forecast: {
            /**
             * @description Distinct unvalued bookings in the common EUR history, after scheduled exclusions.
             * @example 1
             */
            excluded_bookings?: number;
            /**
             * @description A balance, planned payment or savings target lacks a rate for EUR reporting.
             * @example true
             */
            missing_inputs?: boolean;
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The day it starts from, in UTC.
             * @example 2026-06-15
             */
            today: string;
            /** @description One entry per currency of the counted accounts. */
            currencies: components["schemas"]["ForecastCurrency"][];
        };
        /** @description The forecast of one currency. */
        ForecastCurrency: {
            /**
             * @description Income suggestions available without scheduled receipts.
             * @example true
             */
            suggest_income?: boolean;
            /**
             * @description Average scheduled receipts over the next twelve full months.
             * @example 1200.00
             */
            receipts_per_month?: string;
            /** @description Outstanding payments in this currency, including overdue payments. */
            schedule?: components["schemas"]["ForecastPayment"][];
            /**
             * @description Whether interest includes the estimated deduction.
             * @example false
             */
            after_tax: boolean;
            /**
             * @description Estimated deduction from interest, zero before tax.
             * @example 0.00
             */
            estimated_tax: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The balance of today of the counted accounts. Null when none of them has a known balance.
             * @example 1000.00
             */
            balance: string | null;
            /**
             * @description Accounts without a known balance, which are left out.
             * @example 0
             */
            accounts_missing: number;
            /**
             * @description Consecutive months through last month with bookings on every active account, excluding each first month, at most 12.
             * @example 12
             */
            full_months: number;
            /** @description The usual change per month. Null with fewer than 3 full months. */
            usual: components["schemas"]["ForecastUsual"] | null;
            /** @description The end of the running month and of the 12 months after it. Empty without enough history. */
            months: components["schemas"]["ForecastMonth"][];
            /**
             * @description Sum of expected interest over the shown months, after estimated tax when enabled. Null when no counted account has a rate.
             * @example 200.00
             */
            interest: string | null;
            /**
             * @description Usual income plus scheduled receipts minus usual spending plus moved, minus non-savings contracts. Null without enough history.
             * @example 520.00
             */
            left_per_month: string | null;
            /**
             * @description What the goals of the personal or household space need per month. Null without such a goal or without a forecast.
             * @example 400.00
             */
            goals_per_month: string | null;
            /** @description Whether what is left is enough for the goals. Null with goals_per_month. */
            goals_state: components["schemas"]["GoalsState"] | null;
        };
        /** @description What usually changes the balance per month. */
        ForecastUsual: {
            /**
             * @description Monthly scheduled costs excluding savings over the next twelve full months.
             * @example 12.00
             */
            costs?: string;
            /**
             * @description Average income excluding settled recurring payments.
             * @example 3000.00
             */
            income: string;
            /**
             * @description Average spending without the payments of contracts.
             * @example 1800.00
             */
            spending: string;
            /**
             * @description Average saved money without the payments of savings contracts.
             * @example 200.00
             */
            saved: string;
            /**
             * @description Average of what the statistics leave out, such as money moved to a loan or a depot.
             * @example -100.00
             */
            moved: string;
            /**
             * @description Average of the contracts per month over the 12 months ahead, savings contracts included.
             * @example 450.00
             */
            contracts: string;
        };
        /** @description The balance expected at the end of a month. */
        ForecastMonth: {
            /**
             * @description Scheduled income included this month.
             * @example 1200.00
             */
            receipts?: string;
            /**
             * @description Whether interest includes the estimated deduction.
             * @example false
             */
            after_tax: boolean;
            /**
             * @description Estimated deduction from interest, zero before tax.
             * @example 0.00
             */
            estimated_tax: string;
            /**
             * @description The month.
             * @example 2026-06
             */
            month: string;
            /**
             * @description The expected balance.
             * @example 1030.00
             */
            amount: string;
            /**
             * @description The lower end of the range.
             * @example 959.29
             */
            low: string;
            /**
             * @description The upper end of the range.
             * @example 1100.71
             */
            high: string;
            /**
             * @description The contract payments due in it, those overdue in the running month.
             * @example 20.00
             */
            contracts: string;
            /**
             * @description Expected interest due in this month, after estimated tax when enabled.
             * @example 16.99
             */
            interest: string;
            /**
             * @description Principal of fixed-term deposits returning in this month.
             * @example 10000.00
             */
            deposits: string;
        };
        /** @description A savings goal. */
        ExportGoal: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * @description The name of the linked account. Null without one that the goal may count.
             * @example Savings
             */
            account_name: string | null;
            /**
             * @description The amount entered by hand, or null.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description The own data. */
        DataExport: {
            /** @description Personal recipient groups. */
            recipient_groups?: components["schemas"]["RecipientGroup"][];
            /** @description Payment choices on managed accounts. */
            payment_assignments?: components["schemas"]["ExportAssignment"][];
            /** @description Earlier terms on managed accounts. */
            recurring_pattern_history?: components["schemas"]["ExportPattern"][];
            /** @description One entry per applicable space. */
            interest_tax_settings: components["schemas"]["ExportInterestTaxSettings"][];
            overview_settings?: components["schemas"]["OverviewSettings"];
            person: components["schemas"]["ExportPerson"];
            /** @description The household, or null. */
            household: components["schemas"]["ExportHousehold"] | null;
            /** @description The bank applications without the private key. */
            bank_applications: components["schemas"]["BankApplication"][];
            /** @description The bank connections without the session. */
            bank_connections: components["schemas"]["ExportConnection"][];
            /** @description The depot connections without their access. */
            depot_connections?: components["schemas"]["ExportDepotConnection"][];
            /** @description The accounts the person manages. */
            accounts: components["schemas"]["ExportAccount"][];
            /** @description The own shares. */
            shares: components["schemas"]["ExportShare"][];
            /** @description The own budgets and those of the household. */
            budgets: components["schemas"]["ExportBudget"][];
            /** @description The savings goals of the own spaces. */
            goals: components["schemas"]["ExportGoal"][];
            /** @description The own projects and those of the household. */
            projects: components["schemas"]["ExportProject"][];
            /** @description The own kinds of tax marks. */
            tax_kinds: components["schemas"]["TaxKind"][];
            /** @description Your repayments. */
            repayments: components["schemas"]["ExportRepayment"][];
            /** @description Your repayment expectations. */
            repayment_expectations: components["schemas"]["ExportExpectation"][];
            /** @description Your repayment settings. */
            repayment_settings: components["schemas"]["RepaymentSetting"][];
            /** @description The own tax marks with the names of their receipts. */
            tax_marks: components["schemas"]["ExportTaxMark"][];
            /** @description The questions to the own data with their answers, oldest first. */
            conversations: components["schemas"]["ConversationDetail"][];
            notification_settings: components["schemas"]["PushSettings"];
        };
        /**
         * @description A fixed kind of tax mark. It says what a payment was for.
         * @enum {string}
         */
        TaxKindKey: "work" | "home" | "insurance" | "health" | "donations" | "childcare" | "other";
        /** @description A kind a person added. */
        TaxKind: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name.
             * @example Home office
             */
            name: string;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A page of TaxKind entries. */
        TaxKindList: {
            /** @description The entries. */
            items: components["schemas"]["TaxKind"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The name of a kind. */
        TaxKindInput: {
            /**
             * @description The name.
             * @example Home office
             */
            name: string;
        };
        /** @description A year with tax marks. */
        TaxYear: {
            /**
             * @description The year.
             * @example 2026
             */
            year: number;
            /**
             * @description The number of marks.
             * @example 3
             */
            marks: number;
            /**
             * @description The number of receipts.
             * @example 2
             */
            receipts: number;
        };
        /** @description A page of TaxYear entries. */
        TaxYearList: {
            /** @description The entries. */
            items: components["schemas"]["TaxYear"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A file attached to a mark. */
        TaxReceipt: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name of the file.
             * @example receipt.pdf
             */
            name: string;
            /**
             * @description The type, told from the content.
             * @example application/pdf
             * @enum {string}
             */
            content_type: "application/pdf" | "image/jpeg" | "image/png";
            /**
             * @description The size.
             * @example 12345
             */
            size_bytes: number;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A transaction a person marked for their tax return. */
        TaxMark: {
            /**
             * @description Decimal remaining in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            remaining_eur?: string;
            /**
             * @description Decimal repaid in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            repaid_eur?: string;
            /**
             * @description Decimal personal in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            personal_eur?: string;
            /**
             * @description Decimal amount in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            amount_eur?: string;
            /**
             * @description The counterparty account belongs to the same area or is visible from a personal account.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * @description Whether the person still sees the transaction. Without sight the values of the booking are those at the time of the mark.
             * @example true
             */
            transaction_visible: boolean;
            /**
             * @description The day it was booked.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The original purchase share as a positive magnitude or zero. Omitted for incoming money.
             * @example 6.17
             */
            personal?: string;
            /**
             * @description How much of that share was paid back. Omitted for incoming money.
             * @example 2.00
             */
            repaid?: string;
            /**
             * @description The purchase share still borne by the person. Omitted for incoming money.
             * @example 4.17
             */
            remaining?: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The account, or null without sight.
             * @example Current account
             */
            account_name: string | null;
            /**
             * @description The purpose text, or null without sight.
             * @example Invoice 42
             */
            purpose: string | null;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
            /** @description The fixed kind, or null for an own one. */
            kind_key: components["schemas"]["TaxKindKey"] | null;
            /**
             * Format: uuid
             * @description The own kind, or null for a fixed one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            kind_id: string | null;
            /**
             * @description The name of the own kind, or null.
             * @example Home office
             */
            kind_name: string | null;
            /**
             * @description A note of the person.
             * @example Laptop
             */
            note: string;
            /**
             * @description The year the person set, or null to follow the booking date.
             * @example 2025
             */
            tax_year: number | null;
            /**
             * @description The year the mark counts for.
             * @example 2026
             */
            year: number;
            /** @description The receipts, oldest first. */
            receipts: components["schemas"]["TaxReceipt"][];
        };
        /** @description A page of TaxMark entries. */
        TaxMarkList: {
            /**
             * @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date.
             * @example 1
             */
            excluded_bookings?: number;
            /** @description The entries. */
            items: components["schemas"]["TaxMark"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A transaction to mark. Exactly one of kind_key and kind_id. */
        TaxMarkInput: {
            /**
             * Format: uuid
             * @description The transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /** @description A fixed kind. Give it or kind_id. */
            kind_key?: components["schemas"]["TaxKindKey"] | null;
            /**
             * Format: uuid
             * @description An own kind. Give it or kind_key.
             * @example 01970000-0000-7000-8000-000000000001
             */
            kind_id?: string | null;
            /**
             * @description A note of the person.
             * @example Laptop
             */
            note?: string;
            /**
             * @description The year it counts for, or null to follow the booking date.
             * @example 2025
             */
            tax_year?: number | null;
        };
        /** @description What can change of a mark. Exactly one of kind_key and kind_id. */
        TaxMarkUpdate: {
            /** @description A fixed kind. Give it or kind_id. */
            kind_key?: components["schemas"]["TaxKindKey"] | null;
            /**
             * Format: uuid
             * @description An own kind. Give it or kind_key.
             * @example 01970000-0000-7000-8000-000000000001
             */
            kind_id?: string | null;
            /**
             * @description A note of the person.
             * @example Laptop
             */
            note: string;
            /**
             * @description The year it counts for, or null to follow the booking date.
             * @example 2025
             */
            tax_year: number | null;
        };
        /** @description A receipt to attach. */
        TaxReceiptInput: {
            /**
             * Format: binary
             * @description A PDF, JPEG or PNG file of at most 10 MiB.
             */
            file: string;
        };
        /** @description What goes with a deletion. */
        TaxMarkCount: {
            /**
             * @description The tax marks of everybody, those of former members too.
             * @example 2
             */
            marks: number;
            /**
             * @description Their receipts.
             * @example 1
             */
            receipts: number;
        };
        /** @description Whether files can be stored. */
        FileStorage: {
            /**
             * @description ready, not_configured without a store, or unavailable when the store does not answer or cannot be used.
             * @example ready
             * @enum {string}
             */
            state: "ready" | "not_configured" | "unavailable";
        };
        /** @description The name of a receipt. The file is in the export of its year. */
        ExportTaxReceipt: {
            /**
             * @description The name of the file.
             * @example receipt.pdf
             */
            name: string;
            /**
             * @description The type.
             * @example application/pdf
             */
            content_type: string;
            /**
             * @description The size.
             * @example 12345
             */
            size_bytes: number;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description An own tax mark. */
        ExportTaxMark: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * @description The day it was booked.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The original purchase share as a positive magnitude or zero. Omitted for incoming money.
             * @example 6.17
             */
            personal?: string;
            /**
             * @description How much of that share was paid back. Omitted for incoming money.
             * @example 2.00
             */
            repaid?: string;
            /**
             * @description The purchase share still borne by the person. Omitted for incoming money.
             * @example 4.17
             */
            remaining?: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /** @description The fixed kind, or null for an own one. */
            kind_key: components["schemas"]["TaxKindKey"] | null;
            /**
             * @description The name of the own kind, or null.
             * @example Home office
             */
            kind_name: string | null;
            /**
             * @description A note of the person.
             * @example Laptop
             */
            note: string;
            /**
             * @description The year the person set, or null.
             * @example 2025
             */
            tax_year: number | null;
            /**
             * @description The year the mark counts for.
             * @example 2026
             */
            year: number;
            /** @description The receipts. */
            receipts: components["schemas"]["ExportTaxReceipt"][];
        };
        /** @description What a project may cost. Only spending in this currency counts against it. */
        ProjectBudget: {
            /**
             * @description Above zero.
             * @example 500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
        };
        /** @description A project to add. */
        ProjectInput: {
            /**
             * Format: uuid
             * @description The space it belongs to.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
        };
        /** @description What can change of a project. */
        ProjectUpdate: {
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
        };
        /** @description A sum of one currency. */
        ProjectAmount: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Spent. A refund reduces it.
             * @example 420.50
             */
            amount: string;
        };
        /** @description A project with what it costs. */
        Project: {
            /**
             * @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date.
             * @example 1
             */
            excluded_bookings?: number;
            /**
             * @description Decimal budget in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            budget_eur?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
            /**
             * @description The budget less the spending in its currency, negative when more is spent. Null without a budget.
             * @example 79.50
             */
            budget_left: string | null;
            /**
             * Format: date-time
             * @description When it was closed, or null while it is open.
             * @example 2026-07-20T10:00:00Z
             */
            closed_at: string | null;
            /**
             * @description The number of its transactions, those that do not count too.
             * @example 12
             */
            transactions: number;
            /** @description What it costs per currency, empty without spending. */
            spent: components["schemas"]["ProjectAmount"][];
        };
        /** @description A page of Project entries. */
        ProjectList: {
            /** @description The entries. */
            items: components["schemas"]["Project"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The spending of a subcategory in a project. */
        ProjectSubcategory: {
            /** @description Two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent. A refund reduces it.
             * @example 120.50
             */
            spent: string;
        };
        /** @description The spending of a main category in a project. */
        ProjectCategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /** @description The spending per subcategory, which the main category includes. */
            subcategories: components["schemas"]["ProjectSubcategory"][];
        };
        /** @description What a project costs in one currency. */
        ProjectCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The total.
             * @example 420.50
             */
            spent: string;
            /** @description Per main category, the largest first. */
            categories: components["schemas"]["ProjectCategory"][];
        };
        /** @description A project with its spending per currency and category. */
        ProjectDetail: {
            project: components["schemas"]["Project"];
            /** @description One entry per currency with spending. */
            currencies: components["schemas"]["ProjectCurrency"][];
        };
        /** @description A transaction of a project. */
        ProjectTransaction: {
            /**
             * @description Decimal counted in EUR reporting. Absent without an eligible ECB rate or source amount.
             * @example 25.00
             */
            counted_eur?: string;
            transaction: components["schemas"]["Transaction"];
            /**
             * @description What counts, with the sign of the booking. Null when it does not count as spending.
             * @example -12.34
             */
            counted_amount: string | null;
        };
        /** @description A page of ProjectTransaction entries. */
        ProjectTransactionList: {
            /** @description The entries, newest first. */
            items: components["schemas"]["ProjectTransaction"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description Several transactions. */
        ProjectSelection: {
            /** @description The transactions. */
            transaction_ids: string[];
        };
        /**
         * @description Why a transaction was skipped. not_visible: the person does not see it. not_household: a project of the household takes only transactions of household accounts. already_in_project: it is in this project. other_project_closed: it is in a closed project of the same space. not_in_project: it is not in this project.
         * @enum {string}
         */
        ProjectSkipReason: "not_visible" | "not_household" | "already_in_project" | "other_project_closed" | "not_in_project";
        /** @description The transactions skipped for one reason. */
        ProjectSkipped: {
            reason: components["schemas"]["ProjectSkipReason"];
            /**
             * @description How many.
             * @example 2
             */
            count: number;
        };
        /** @description What happened to the transactions of a request. */
        ProjectSelectionResult: {
            /**
             * @description How many were added or taken out.
             * @example 12
             */
            changed: number;
            /**
             * @description How many of the added came from another project of the same space.
             * @example 1
             */
            moved: number;
            /** @description The skipped ones per reason. */
            skipped: components["schemas"]["ProjectSkipped"][];
        };
        /** @description A project. */
        ExportProject: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
            /**
             * Format: date-time
             * @description When it was closed, or null while it is open.
             * @example 2026-07-20T10:00:00Z
             */
            closed_at: string | null;
            /** @description Its transactions, only of accounts the person manages. */
            transaction_ids: string[];
        };
        /** @description A transaction the bank has announced and not booked. */
        PendingTransaction: {
            /**
             * Format: uuid
             * @description The id. It changes with every sync.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Whether the payment moves money between own accounts, independently of manual categorization.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * @description The IBAN of the account when known.
             * @example DE89370400440532013000
             */
            own_iban?: string;
            /**
             * @description Its name.
             * @example Current account
             */
            account_name: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The day the bank names. It is not final.
             * @example 2026-01-15
             */
            date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
        };
        /** @description A page of PendingTransaction entries. */
        PendingTransactionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["PendingTransaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description What a browser needs to subscribe. */
        PushConfig: {
            /**
             * @description The public VAPID key in base64url. Null means the installation sends no notifications.
             * @example BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM
             */
            public_key: string | null;
        };
        /** @description The keys that encrypt a message for one browser. */
        PushSubscriptionKeys: {
            /**
             * @description The public key of the browser in base64url.
             * @example BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM
             */
            p256dh: string;
            /**
             * @description The authentication secret of the browser in base64url.
             * @example tBHItJI5svbpez7KI4CCXg
             */
            auth: string;
        };
        /** @description The subscription of a browser. */
        PushSubscriptionInput: {
            /**
             * Format: uri
             * @description The address of the push service of the browser.
             * @example https://push.example.com/send/abc
             */
            endpoint: string;
            keys: components["schemas"]["PushSubscriptionKeys"];
            locale: components["schemas"]["Language"];
        };
        /** @description A stored subscription. */
        PushSubscription: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
        };
        /** @description What a person hears about. */
        PushSettings: {
            /**
             * @description A message when a bank consent ends soon.
             * @example true
             */
            consent_ending: boolean;
            /**
             * @description A message when a bank sync keeps failing.
             * @example true
             */
            sync_failing: boolean;
            /**
             * @description A message when a charge is much higher than the earlier ones of its counterparty.
             * @example true
             */
            unusual_charge: boolean;
            /**
             * @description A message when a charge may have been booked twice.
             * @example true
             */
            double_charge: boolean;
            /**
             * @description A message when little money is left for the month.
             * @example true
             */
            low_leftover: boolean;
            /**
             * @description A message when the last day to give notice on a contract is near.
             * @example true
             */
            notice_date: boolean;
            /**
             * @description A message when a fixed-term deposit ends soon.
             * @example true
             */
            deposit_ending: boolean;
            /**
             * @description A message when an offer interest rate ends soon.
             * @example true
             */
            offer_ending: boolean;
            /**
             * @description The message about little money comes when less than this amount is left, in each currency.
             * @example 100.00
             */
            low_leftover_below: string;
        };
        /** @description The fields to change. A missing one stays as it is. */
        PushSettingsInput: {
            /**
             * @description A message when a bank consent ends soon.
             * @example true
             */
            consent_ending?: boolean;
            /**
             * @description A message when a bank sync keeps failing.
             * @example true
             */
            sync_failing?: boolean;
            /**
             * @description A message when a charge is much higher than the earlier ones of its counterparty.
             * @example true
             */
            unusual_charge?: boolean;
            /**
             * @description A message when a charge may have been booked twice.
             * @example true
             */
            double_charge?: boolean;
            /**
             * @description A message when little money is left for the month.
             * @example true
             */
            low_leftover?: boolean;
            /**
             * @description A message when the last day to give notice on a contract is near.
             * @example true
             */
            notice_date?: boolean;
            /**
             * @description A message when a fixed-term deposit ends soon.
             * @example true
             */
            deposit_ending?: boolean;
            /**
             * @description A message when an offer interest rate ends soon.
             * @example true
             */
            offer_ending?: boolean;
            /**
             * @description The message about little money comes when less than this amount is left, in each currency.
             * @example 100.00
             */
            low_leftover_below?: string;
        };
        /**
         * @description How a category counts.
         * @enum {string}
         */
        CategoryKind: "income" | "spending" | "saving" | "transfer" | "contribution";
        /** @description Totals count each booking once. A visit belongs to one member. */
        SortingPage: {
            /**
             * Format: date-time
             * @example 2026-12-29T11:00:00Z
             */
            since: string;
            /**
             * Format: date-time
             * @example 2026-12-29T11:00:00Z
             */
            through: string;
            /** @example 2 */
            unsorted: number;
            /** @example 2 */
            suggested: number;
            /** @example 2 */
            recent: number;
            /** @example 2 */
            proposals: number;
            groups: components["schemas"]["SortingGroup"][];
            items: components["schemas"]["Transaction"][];
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor?: string;
        };
        /** @description A group, run or proposed change. Use its reference and version when reviewing it. */
        SortingGroup: {
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /** @example 2 */
            count: number;
            /** @example Shop */
            label: string;
            /** @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa */
            version: string;
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * Format: date-time
             * @example 2026-12-29T11:00:00Z
             */
            applied_at?: string;
            rule?: components["schemas"]["CategoryRuleInput"];
            /**
             * @example income
             * @enum {string}
             */
            category_kind?: "income" | "spending" | "saving";
            /** @example Shop */
            kind?: string;
        };
        /** @description Acknowledge through a displayed cutoff or act on a versioned group or proposal. */
        SortingAction: {
            /** @enum {string} */
            action: "assign" | "accept" | "dismiss" | "acknowledge" | "approve" | "reject";
            /**
             * Format: date-time
             * @example 2026-12-29T11:00:00Z
             */
            through?: string;
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            id?: string;
            /** @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa */
            version?: string;
            /** @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa */
            preview_version?: string;
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            rule?: components["schemas"]["CategoryRuleInput"];
        };
        /**
         * @description manual: set by a person. rule: set by a rule. transfer: recognized as a transfer. ai: applied automatically by the model.
         * @enum {string}
         */
        CategorySource: "manual" | "rule" | "transfer" | "ai";
        /**
         * @description The icon of the main category, inherited by its children.
         * @example cart
         * @enum {string}
         */
        CategoryIcon: "cart" | "house" | "bike" | "film" | "heart" | "zap" | "banknote" | "sun" | "umbrella" | "users" | "landmark" | "file" | "tag" | "disc" | "smartphone" | "more";
        /**
         * @description The color of the main category, inherited by its children.
         * @example orange
         * @enum {string}
         */
        CategoryColor: "orange" | "blue" | "green" | "violet" | "pink" | "teal" | "amber" | "slate";
        /** @description A category of a space. Without a parent it is a main category. */
        Category: {
            icon?: components["schemas"]["CategoryIcon"];
            color?: components["schemas"]["CategoryColor"];
            /**
             * @description Booked transactions in this UTC calendar month, including children. Pending entries are excluded.
             * @example 4
             */
            month_count?: number;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The main category, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            parent_id: string | null;
            /**
             * @description The stable name of a category of the starting set, or null.
             * @example living.groceries
             */
            key: string | null;
            /**
             * @description The name a person gave it, or null for the translated name of the key.
             * @example Garden
             */
            name: string | null;
            kind: components["schemas"]["CategoryKind"];
        };
        /** @description A page of Category entries. */
        CategoryList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Category"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A category to add, with a parent or a kind. */
        CategoryInput: {
            icon?: components["schemas"]["CategoryIcon"];
            color?: components["schemas"]["CategoryColor"];
            /**
             * Format: uuid
             * @description The space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The main category of a subcategory.
             * @example 01970000-0000-7000-8000-000000000001
             */
            parent_id?: string | null;
            /**
             * @description The kind of a main category.
             * @example spending
             * @enum {string|null}
             */
            kind?: "income" | "spending" | "saving" | null;
            /**
             * @description A name of 1 to 100 characters.
             * @example Garden
             */
            name: string;
        };
        /** @description The new name and optional main category mark. Omitted mark fields stay unchanged. */
        CategoryUpdate: {
            icon?: components["schemas"]["CategoryIcon"];
            color?: components["schemas"]["CategoryColor"];
            /**
             * @description A name of 1 to 100 characters, or null for the translated name.
             * @example Garden
             */
            name: string | null;
        };
        /**
         * @description both: every booking, also one of zero. cost: money that leaves the account. income: money that arrives, also a refund. The sign of the booked amount decides, and the amount conditions still compare without it.
         * @example cost
         * @enum {string}
         */
        CategoryRuleDirection: "both" | "cost" | "income";
        /** @description A rule with at least one condition besides its direction. All conditions must hold. */
        CategoryRuleInput: {
            /**
             * Format: uuid
             * @description An entry without sign-in. Only for contributions without a counterparty IBAN. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * Format: uuid
             * @description A signed-in member. Only for contributions without a counterparty IBAN. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description The category the rule sets.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /**
             * @description The lowest number wins, at equal numbers the newest rule.
             * @example 100
             */
            priority: number;
            /**
             * @description Text in the name of the other side, without regard to case.
             * @example Bakery
             */
            counterparty?: string | null;
            /**
             * @description The IBAN of the other side. Spaces and case do not count.
             * @example DE02120300000000202051
             */
            counterparty_iban?: string | null;
            /**
             * @description Text in the purpose, without regard to case.
             * @example Invoice
             */
            purpose?: string | null;
            /**
             * @description The least amount, without its sign.
             * @example 10.00
             */
            amount_min?: string | null;
            /**
             * @description The most amount, without its sign.
             * @example 10.00
             */
            amount_max?: string | null;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code?: string | null;
            /** @description Which bookings the rule may sort. Without it, a new rule or its preview takes both, and a change or its preview keeps the stored value. */
            direction?: components["schemas"]["CategoryRuleDirection"];
        };
        /** @description A rule to try. */
        CategoryRulePreviewInput: components["schemas"]["CategoryRuleInput"] & {
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            cursor?: string;
            /** @example 20 */
            limit?: number;
            /**
             * Format: uuid
             * @description The rule being changed, or null for a new one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            rule_id?: string | null;
        };
        /** @description A rule of a space. */
        CategoryRule: {
            /**
             * Format: uuid
             * @description An entry without sign-in. Only for contributions without a counterparty IBAN. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            person_id?: string;
            /**
             * Format: uuid
             * @description A signed-in member. Only for contributions without a counterparty IBAN. Supply at most one target.
             * @example 01970000-0000-7000-8000-000000000003
             */
            user_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The category the rule sets.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /**
             * @description The lowest number wins, at equal numbers the newest rule.
             * @example 100
             */
            priority: number;
            /**
             * @description Text in the name of the other side, without regard to case.
             * @example Bakery
             */
            counterparty: string | null;
            /**
             * @description The IBAN of the other side. Spaces and case do not count.
             * @example DE02120300000000202051
             */
            counterparty_iban: string | null;
            /**
             * @description Text in the purpose, without regard to case.
             * @example Invoice
             */
            purpose: string | null;
            /**
             * @description The least amount, without its sign.
             * @example 10.00
             */
            amount_min: string | null;
            /**
             * @description The most amount, without its sign.
             * @example 10.00
             */
            amount_max: string | null;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string | null;
            /** @description Which bookings the rule may sort. Every answer and the export carry it. */
            direction?: components["schemas"]["CategoryRuleDirection"];
        };
        /** @description A page of CategoryRule entries. */
        CategoryRuleList: {
            /** @description The entries of this page. */
            items: components["schemas"]["CategoryRule"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A transaction the conditions hit. */
        CategoryRuleMatch: {
            transaction: components["schemas"]["Transaction"];
            /**
             * @description Whether saving gives it another category or source.
             * @example true
             */
            changed: boolean;
            /**
             * Format: uuid
             * @description The category after saving, or null for Unsorted. Another rule can win, so it is not always the one of the rule.
             * @example 01970000-0000-7000-8000-000000000001
             */
            new_category_id: string | null;
        };
        /** @description What a rule would do. */
        CategoryRulePreview: {
            /**
             * Format: uuid
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor?: string;
            /** @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa */
            version?: string;
            /**
             * @description Transactions the conditions hit.
             * @example 12
             */
            matched: number;
            /**
             * @description Transactions that get another category or source by saving.
             * @example 3
             */
            changed: number;
            /** @description Up to 50 matches from the requested offset, newest first, before saving. */
            items: components["schemas"]["CategoryRuleMatch"][];
        };
        /** @description The category to set. */
        TransactionCategoryInput: {
            /**
             * Format: uuid
             * @description The category, or null for Unsorted.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string | null;
        };
        /**
         * @description Whose figures.
         * @enum {string}
         */
        StatisticsView: "person" | "household";
        /**
         * @description What the transactions add up to. remaining is income and spending together. after_saving includes net savings too.
         * @enum {string}
         */
        StatisticsFigure: "income" | "spending" | "remaining" | "saved" | "after_saving";
        /** @description The figures of a month, per currency. */
        Statistics: {
            period?: components["schemas"]["ReportPeriod"];
            /**
             * @description Number of bookings without a quote in the monthly EUR series.
             * @example 1
             */
            excluded_bookings?: number;
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The chosen month.
             * @example 2026-01
             */
            month: string;
            /** @description One entry per currency. Nothing is converted. */
            currencies: components["schemas"]["StatisticsCurrency"][];
        };
        /** @description A field of one booking. */
        RecipientSeed: {
            /**
             * Format: uuid
             * @description Visible booking.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * @description Which field to match.
             * @example name
             * @enum {string}
             */
            kind: "name" | "iban";
        };
        /** @description One normalized name or IBAN. */
        RecipientAlias: {
            /**
             * Format: uuid
             * @description Alias identifier.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Which field to match.
             * @example name
             * @enum {string}
             */
            kind: "name" | "iban";
            /**
             * @description Normalized value.
             * @example Bakery
             */
            value: string;
        };
        /** @description Personal grouping. */
        RecipientGroup: {
            /**
             * Format: uuid
             * @description Group identifier.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Personal display name.
             * @example Bakery
             */
            name: string;
            /** @description Visible members. */
            aliases: components["schemas"]["RecipientAlias"][];
        };
        /** @description Personal groups. */
        RecipientGroups: {
            /** @description The groups. */
            items: components["schemas"]["RecipientGroup"][];
        };
        /** @description Supply at least one seed on creation. Omitted members stay as they are. */
        RecipientGroupInput: {
            /**
             * @description Personal display name.
             * @example Bakery
             */
            name: string;
            /** @description New members. */
            add?: components["schemas"]["RecipientSeed"][];
            /** @description Alias identifiers to remove. */
            remove?: string[];
        };
        /** @description The counted amount in one month. */
        RecipientMonth: {
            /**
             * @description Calendar month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description Signed sum of the counted payments.
             * @example -12.40
             */
            total: string;
            /**
             * @description Included in the average.
             * @example true
             */
            eligible: boolean;
        };
        /** @description Signed amounts for one recipient in the selected view and period. */
        RecipientReport: {
            /**
             * @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date.
             * @example 1
             */
            excluded_bookings?: number;
            /**
             * @description Display name or IBAN.
             * @example Bakery
             */
            name: string;
            /**
             * Format: uuid
             * @description Personal group when assigned.
             * @example 01970000-0000-7000-8000-000000000001
             */
            group_id?: string;
            /**
             * @description Number of payments.
             * @example 2
             */
            count: number;
            /**
             * @description Signed sum of the counted payments. Empty in EUR mode when every payment lacks a rate.
             * @example -12.40
             */
            total: string;
            /**
             * @description Signed average over eligible months.
             * @example -12.40
             */
            average?: string;
            /**
             * @description Complete months after the first month of history.
             * @example 2
             */
            average_months: number;
            /** @description Monthly course including inactive months. Months with only unvalued payments are omitted in EUR mode. */
            months: components["schemas"]["RecipientMonth"][];
            payments: components["schemas"]["StatisticsTransactionList"];
        };
        /** @description One of the largest recipients on either side. */
        StatisticsRecipient: {
            /**
             * Format: uuid
             * @description Most frequent assigned category among the payments, with ties in UUID order.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id?: string;
            /**
             * @description Payments in this group and month.
             * @example 2
             */
            count?: number;
            /**
             * Format: uuid
             * @description Visible booking.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * @description Side of the statistics.
             * @example spending
             * @enum {string}
             */
            side: "income" | "spending" | "saved";
            /**
             * @description Display name or IBAN.
             * @example Bakery
             */
            name: string;
            /**
             * @description Signed sum of the counted payments.
             * @example -12.40
             */
            total: string;
        };
        /** @description A payment choice. No target means removed. */
        ExportAssignment: {
            /**
             * Format: uuid
             * @description Visible booking.
             * @example 01970000-0000-7000-8000-000000000001
             */
            transaction_id: string;
            /**
             * Format: uuid
             * @description Contract when assigned.
             * @example 01970000-0000-7000-8000-000000000001
             */
            contract_id?: string;
            /**
             * Format: uuid
             * @description Income when assigned.
             * @example 01970000-0000-7000-8000-000000000001
             */
            recurring_income_id?: string;
            /**
             * @description Reserved occurrence.
             * @example 2026-01-15
             */
            due_on?: string;
        };
        /** @description Earlier terms before a switch. */
        ExportPattern: {
            /**
             * Format: uuid
             * @description Contract when assigned.
             * @example 01970000-0000-7000-8000-000000000001
             */
            contract_id?: string;
            /**
             * Format: uuid
             * @description Income when assigned.
             * @example 01970000-0000-7000-8000-000000000001
             */
            recurring_income_id?: string;
            /**
             * @description Exclusive end.
             * @example 2026-01-15
             */
            until_on: string;
            /**
             * @description Scheduled anchor.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * Format: uuid
             * @description Previous account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Payment amount.
             * @example -12.40
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Name to match.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description IBAN to match.
             * @example
             */
            counterparty_iban: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Custom interval count.
             * @example 2
             */
            interval_count?: number;
            /**
             * @description Custom interval unit.
             * @example week
             */
            interval_unit?: string;
        };
        /** @description The figures of one currency. */
        StatisticsCurrency: {
            /** @description Top recipients by income and spending. */
            recipients?: components["schemas"]["StatisticsRecipient"][];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /** @description The chosen month and up to 12 before it, oldest first. */
            months: components["schemas"]["StatisticsMonth"][];
            /**
             * @description How many full months the averages cover.
             * @example 12
             */
            average_months: number;
            /** @description The spending per category, the largest of the chosen month first. */
            categories: components["schemas"]["StatisticsCategory"][];
            /** @description Those with the most spending in the chosen month. */
            counterparties: components["schemas"]["StatisticsCounterparty"][];
            /** @description The course of the balances, oldest first. */
            balances: components["schemas"]["StatisticsBalance"][];
        };
        /** @description The figures of one month. */
        StatisticsMonth: {
            /**
             * @description First day of the period. Only with period.
             * @example 2026-12-28
             */
            from?: string;
            /**
             * @description Last day of the period, included. Only with period.
             * @example 2027-01-27
             */
            to?: string;
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description What came in.
             * @example 2500.00
             */
            income: string;
            /**
             * @description What was spent.
             * @example 1800.00
             */
            spending: string;
            /**
             * @description Income minus spending.
             * @example 700.00
             */
            remaining: string;
            /**
             * @description Booked to savings categories. A payout reduces it.
             * @example 200.00
             */
            saved: string;
            /**
             * @description What is left in percent of the income, or null without income.
             * @example 28.0
             */
            savings_rate: string | null;
        };
        /** @description The spending of a main category. */
        StatisticsCategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent in the chosen month. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description Spent the month before, or null before the oldest transaction.
             * @example 98.00
             */
            previous_month: string | null;
            /**
             * @description Spent in the same month a year before, or null.
             * @example 110.00
             */
            same_month_last_year: string | null;
            /**
             * @description The average of the full months before, or null without one.
             * @example 104.25
             */
            average: string | null;
            /** @description The spending per subcategory, which the main category includes. */
            subcategories: components["schemas"]["StatisticsSubcategory"][];
        };
        /** @description The spending of a subcategory. */
        StatisticsSubcategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent in the chosen month. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description Spent the month before, or null before the oldest transaction.
             * @example 98.00
             */
            previous_month: string | null;
            /**
             * @description Spent in the same month a year before, or null.
             * @example 110.00
             */
            same_month_last_year: string | null;
            /**
             * @description The average of the full months before, or null without one.
             * @example 104.25
             */
            average: string | null;
        };
        /** @description The spending with a counterparty. */
        StatisticsCounterparty: {
            /**
             * @description The newest spelling of the name.
             * @example Bakery
             */
            name: string;
            /**
             * @description Spent in the chosen month.
             * @example 42.00
             */
            spent: string;
        };
        /** @description The balance at the end of a month, or today for the running one. */
        StatisticsBalance: {
            /**
             * @description First day of the period. Only with period.
             * @example 2026-12-28
             */
            from?: string;
            /**
             * @description Last day of the period, included. Only with period.
             * @example 2027-01-27
             */
            to?: string;
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description The sum of the accounts with a known balance.
             * @example 1234.56
             */
            amount: string;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
            /**
             * @description Accounts without a known balance, which the amount leaves out.
             * @example 0
             */
            accounts_missing: number;
            /**
             * @description Accounts whose depot value is old. The amount holds them.
             * @example 0
             */
            accounts_stale?: number;
        };
        /** @description What is owned and owed, per currency. */
        NetWorth: {
            period?: components["schemas"]["ReportPeriod"];
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The chosen month.
             * @example 2026-01
             */
            month: string;
            /** @description One entry per currency with a known balance in one of the months. Nothing is converted. */
            currencies: components["schemas"]["NetWorthCurrency"][];
            /** @description The currencies in which no balance is known in any of the months. They have no figure, not even zero. */
            missing_currencies?: components["schemas"]["NetWorthMissingCurrency"][];
        };
        /** @description A currency without any known balance. */
        NetWorthMissingCurrency: {
            /**
             * @description ISO 4217.
             * @example USD
             */
            currency: string;
            /**
             * @description The accounts of the chosen month without a known balance.
             * @example 1
             */
            accounts_missing: number;
            /** @description These accounts, by name. */
            accounts: components["schemas"]["NetWorthAccount"][];
        };
        /** @description Accounts of one kind. */
        WorthKind: {
            kind: components["schemas"]["AccountKind"];
            /**
             * @description Number of accounts.
             * @example 2
             */
            count: number;
            /**
             * @description Signed subtotal if all values are known.
             * @example 12.00
             */
            amount?: string;
        };
        /** @description The net worth in one currency. */
        NetWorthCurrency: {
            /** @description Accounts by kind in the chosen month. */
            composition?: components["schemas"]["WorthKind"][];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /** @description Up to 13 months, oldest first, only those with a known balance. */
            months: components["schemas"]["NetWorthMonth"][];
            /** @description The accounts of the chosen month, by name. */
            accounts: components["schemas"]["NetWorthAccount"][];
            /**
             * @description Accounts of the chosen month without a known balance, also when the month has no amount.
             * @example 0
             */
            accounts_missing?: number;
            /**
             * @description Accounts of the chosen month whose depot value is old.
             * @example 0
             */
            accounts_stale?: number;
        };
        /** @description The net worth at the end of a month, or today for the running one. */
        NetWorthMonth: {
            /**
             * @description Signed change since the previous month end.
             * @example 12.00
             */
            change?: string;
            /**
             * @description Signed change since the same month last year.
             * @example 12.00
             */
            year_change?: string;
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description The net worth: assets and debts together.
             * @example 4700.00
             */
            amount: string;
            /**
             * @description The sum of all parts above zero.
             * @example 5000.00
             */
            assets: string;
            /**
             * @description The sum of all parts below zero, a negative number or 0.
             * @example -300.00
             */
            debts: string;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
            /**
             * @description Accounts without a known balance, which the amount leaves out.
             * @example 0
             */
            accounts_missing: number;
            /**
             * @description Accounts whose depot value is old. The amount holds them.
             * @example 0
             */
            accounts_stale?: number;
        };
        /** @description What an account counts in the chosen month. */
        NetWorthAccount: {
            /**
             * @description Value at the previous month end.
             * @example 12.00
             */
            previous?: string;
            /**
             * @description Signed change since the previous month end.
             * @example 12.00
             */
            change?: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Depot
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description What it counts in the view, negative for a debt. Null when no balance is known.
             * @example 5000.00
             */
            amount: string | null;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
            valuation?: components["schemas"]["Valuation"];
        };
        /** @description A transaction behind a figure. */
        StatisticsTransaction: {
            /**
             * @description Signed decimal after attribution, repayment adjustments and conversion at the booking date. Absent without an eligible rate or in native reporting.
             * @example -36.00
             */
            counted_eur?: string;
            transaction: components["schemas"]["Transaction"];
            /**
             * @description What it counts in the view, with the sign of the booking.
             * @example -6.17
             */
            counted_amount: string;
        };
        /** @description A page of StatisticsTransaction entries. */
        StatisticsTransactionList: {
            /**
             * @description Distinct bookings excluded from EUR reporting because no quote covers their date, before pagination.
             * @example 1
             */
            excluded_bookings?: number;
            /** @description The entries of this page. */
            items: components["schemas"]["StatisticsTransaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A question in own words. */
        QuestionInput: {
            /**
             * Format: uuid
             * @description One space for the question and its context. Older conversations may have no space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id?: string;
            /**
             * @description 1 to 1000 characters.
             * @example What did groceries cost in the summer?
             */
            question: string;
        };
        /** @description A conversation in the list. */
        Conversation: {
            /**
             * Format: uuid
             * @description One space for the question and its context. Older conversations may have no space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The first question.
             * @example What did groceries cost in the summer?
             */
            title: string;
            /**
             * @description A query of the conversation returned data of the household. Such a conversation is deleted when the person leaves the household.
             * @example false
             */
            has_household_data: boolean;
            /**
             * Format: date-time
             * @description When it started.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When the last question was asked or answered.
             * @example 2026-01-15T08:00:00Z
             */
            updated_at: string;
        };
        /** @description A page of conversations. */
        ConversationList: {
            /** @description Newest first. */
            items: components["schemas"]["Conversation"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A conversation with its questions. */
        ConversationDetail: {
            /**
             * Format: uuid
             * @description The disclosure this conversation can continue under. An absent revision requires a new conversation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            disclosure_revision?: string;
            /**
             * Format: uuid
             * @description One space for the question and its context. Older conversations may have no space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The first question.
             * @example What did groceries cost in the summer?
             */
            title: string;
            /**
             * @description A query of the conversation returned data of the household. Such a conversation is deleted when the person leaves the household.
             * @example false
             */
            has_household_data: boolean;
            /**
             * Format: date-time
             * @description When it started.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When the last question was asked or answered.
             * @example 2026-01-15T08:00:00Z
             */
            updated_at: string;
            /** @description Oldest first. */
            questions: components["schemas"]["ConversationQuestion"][];
        };
        /**
         * @description How far a question is.
         * @example answered
         * @enum {string}
         */
        QuestionState: "running" | "answered" | "failed";
        /**
         * @description Why a question failed.
         * @example budget_spent
         * @enum {string}
         */
        QuestionError: "budget_spent" | "model_failed" | "no_answer" | "switched_off" | "interrupted";
        /** @description A question with its answer. */
        ConversationQuestion: {
            /**
             * Format: uuid
             * @description One space for the question and its context. Older conversations may have no space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id?: string;
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description As the person typed it.
             * @example What did groceries cost in the summer?
             */
            question: string;
            state: components["schemas"]["QuestionState"];
            /** @description Why it failed, or null. */
            error_code: components["schemas"]["QuestionError"] | null;
            /** @description The parts of the sentence in order, or null when there is no text to show. */
            answer: components["schemas"]["AnswerPart"][] | null;
            /** @description The queries that ran, in order. */
            queries: components["schemas"]["ConversationQuery"][];
            /**
             * Format: date-time
             * @description When it was asked.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A piece of an answer. The server fills the values from the results of the queries, the client formats them. */
        AnswerPart: {
            /**
             * @description What the value is.
             * @example amount
             * @enum {string}
             */
            kind: "text" | "amount" | "percent" | "date" | "month" | "count" | "category";
            /**
             * @description Plain text for a text, a decimal for an amount or a percent, YYYY-MM-DD for a date, YYYY-MM for a month, an integer for a count, the name the model got for a category.
             * @example 123.45
             */
            value: string;
            /**
             * @description ISO 4217, for an amount.
             * @example EUR
             */
            currency?: string;
            /**
             * @description The categories, for a category.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids?: string[];
        };
        /** @description A query that ran for a question, with its result. A list is empty when the query has no such result. */
        ConversationQuery: {
            /** @description A planned contribution lacks a rate in EUR reporting. */
            missing_rate?: boolean;
            /** @description Distinct bookings excluded from EUR reporting because no exchange rate covers their date. */
            excluded_bookings?: number;
            /**
             * @description The query.
             * @example category_sums
             * @enum {string}
             */
            tool: "category_sums" | "compare_periods" | "contracts" | "search_transactions";
            /**
             * @description person or household, for sums and contracts. Empty for a search.
             * @example person
             */
            view: string;
            /**
             * @description The first month (YYYY-MM) of sums, or the first day (YYYY-MM-DD) of a search. Empty without one.
             * @example 2026-06
             */
            from: string;
            /**
             * @description The last month or day, which is included.
             * @example 2026-08
             */
            to: string;
            /**
             * @description The first month of the compared period. Empty without one.
             * @example 2025-06
             */
            compare_from: string;
            /**
             * @description The last month of the compared period.
             * @example 2025-08
             */
            compare_to: string;
            /**
             * @description The categories the query was limited to.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids: string[];
            /**
             * @description The text a search looked for.
             * @example Bakery
             */
            text: string;
            /**
             * Format: uuid
             * @description Set when the query was limited to the personal space, because AI is off for the household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string | null;
            /**
             * @description There are more rows than the result holds.
             * @example false
             */
            truncated: boolean;
            /** @description The sums per currency of a sum or comparison. */
            totals: components["schemas"]["QueryTotal"][];
            /** @description The sums per category. */
            categories: components["schemas"]["QueryCategory"][];
            /** @description The contracts that have not ended. */
            contracts: components["schemas"]["QueryContract"][];
            /** @description The sums of the contracts per currency. */
            contract_totals: components["schemas"]["ContractTotal"][];
            /** @description The found transactions, newest first. */
            transactions: components["schemas"]["QueryTransaction"][];
            /** @description Over all payments that match a search, not only the listed ones: per currency, with the own shares and without transfers. */
            search_totals: components["schemas"]["QuerySearchTotal"][];
        };
        /** @description A figure, with the compared period when there is one. */
        QueryFigure: {
            /**
             * @description In the chosen period.
             * @example 123.45
             */
            amount: string;
            /**
             * @description In the compared period, or null without one.
             * @example 100.00
             */
            compared: string | null;
            /**
             * @description Amount minus compared, or null.
             * @example 23.45
             */
            difference: string | null;
            /**
             * @description The difference in percent of the compared amount, or null when that is zero or there is none.
             * @example 23.5
             */
            change_percent: string | null;
        };
        /** @description The sums of one currency. */
        QueryTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            income: components["schemas"]["QueryFigure"];
            spending: components["schemas"]["QueryFigure"];
            remaining: components["schemas"]["QueryFigure"];
            saved: components["schemas"]["QueryFigure"];
        };
        /** @description The sum of one category. */
        QueryCategory: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description What the figure adds up.
             * @example spending
             * @enum {string}
             */
            side: "income" | "spending" | "saved";
            /**
             * @description A row of a main category, not of a subcategory.
             * @example false
             */
            is_main: boolean;
            /**
             * @description Empty for the transactions without a category.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids: string[];
            /**
             * @description In the chosen period.
             * @example 123.45
             */
            amount: string;
            /**
             * @description In the compared period, or null without one.
             * @example 100.00
             */
            compared: string | null;
            /**
             * @description Amount minus compared, or null.
             * @example 23.45
             */
            difference: string | null;
            /**
             * @description The difference in percent of the compared amount, or null when that is zero or there is none.
             * @example 23.5
             */
            change_percent: string | null;
        };
        /** @description A contract in a result. */
        QueryContract: {
            /**
             * @description The name of the contract.
             * @example Electricity
             */
            name: string;
            /**
             * @description The part of one payment that counts in the view.
             * @example 123.45
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * Format: int32
             * @description Number of weeks or months between occurrences.
             */
            interval_count?: number;
            /**
             * @description Weeks are seven days. Months clamp to the last calendar day.
             * @enum {string}
             */
            interval_unit?: "week" | "month";
            /**
             * @description The next due date.
             * @example 2026-02-01
             */
            next_due: string;
        };
        /** @description A found transaction. */
        QueryTransaction: {
            /**
             * @description The counterparty account belongs to the same area or is visible from a personal account.
             * @example false
             */
            own_transfer?: boolean;
            /**
             * Format: uuid
             * @description The id of the transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description YYYY-MM-DD.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The counterparty.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The purpose.
             * @example Bread
             */
            purpose: string;
            /**
             * @description The text that names the booking: the other side, else the purpose, else a text of the bank. Left out when title_key names it.
             * @example Bakery
             */
            title?: string;
            /** @description The kind of booking when no text names it. Left out when title is present. */
            title_key?: components["schemas"]["TitleKey"];
            /**
             * @description The full amount of the transaction.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
        };
        /** @description All payments that match a search, of one currency. */
        QuerySearchTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description How many payments match.
             * @example 3
             */
            count: number;
            /**
             * @description What was spent, less refunds, as in the statistics.
             * @example 123.45
             */
            spent: string;
            /**
             * @description What came in as income.
             * @example 123.45
             */
            received: string;
            /**
             * @description What was put aside.
             * @example 123.45
             */
            saved: string;
        };
    };
    responses: {
        /**
         * @description 400 invalid input, 401 invalid credentials or session, 403 forbidden,
         *     404 unknown route, 405 wrong method, 409 duplicate, enrollment or last sign-in method conflict, 413 too large,
         *     410 stale provider result, 415 wrong content type, 429 throttled,
         *     500 internal failure, 502 provider failure.
         */
        AuthProblem: {
            headers: {
                /**
                 * @description A direct OIDC callback clears the proof with Max-Age=0 and past Expires
                 *     only if it consumed the matching attempt. A passkey finish clears
                 *     the ceremony cookie after the Origin check succeeds.
                 */
                "Set-Cookie"?: string;
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["AuthProblem"];
            };
        };
        /** @description An error. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
        Reporting: "EUR";
        /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
        Period: "own";
        /** @description Exact trusted HTTPS origin without a trailing slash. */
        AuthOrigin: string;
        /**
         * @description The most entries of a page.
         * @example 50
         */
        Limit: number;
        /**
         * @description The next_cursor of the page before.
         * @example 01970000-0000-7000-8000-000000000001
         */
        Cursor: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    createHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    compareHousehold: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description The booking month. Defaults to this month in UTC.
                 * @example 2026-06
                 */
                month?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["HouseholdComparison"][];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    addHouseholdPerson: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateHouseholdPerson: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description An entry in this household.
                 * @example 01970000-0000-7000-8000-000000000003
                 */
                person_id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdPersonInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateHouseholdShares: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdSharesInput"];
            };
        };
        responses: {
            /** @description All allocations were saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
        };
    };
    removeHouseholdPerson: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description An entry in this household.
                 * @example 01970000-0000-7000-8000-000000000003
                 */
                person_id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RemoveHouseholdPersonInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    leaveHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listInvitations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvitationInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invitation"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    withdrawInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                invitation_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listReceivedInvitations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReceivedInvitationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    acceptInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    declineInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listBankApplications: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplicationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankApplicationInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplication"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    deleteBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    renameBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * @description A display name for this access.
                     * @example Personal
                     */
                    name: string;
                };
            };
        };
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listBankCountries: {
        parameters: {
            query?: {
                /** @description Cashflut access ID. Required with multiple accesses. */
                bank_application_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "items": [
                     *         "AT",
                     *         "DE"
                     *       ],
                     *       "next_cursor": null
                     *     }
                     */
                    "application/json": components["schemas"]["BankCountryList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    listBanks: {
        parameters: {
            query: {
                /** @description Cashflut access ID. Required with multiple accesses. */
                bank_application_id?: string;
                /**
                 * @description The country as two letters.
                 * @example DE
                 */
                country: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    getBankLogoContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the logo.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The picture. */
            200: {
                headers: {
                    /**
                     * @description The answer has a file name.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "image/png": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listBankConnections: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankConnectionInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    authorizeBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthorizeInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    syncBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queued or already active. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listDepotConnections: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotConnectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createDepotConnection: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["DepotConnectionInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getDepotConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotConnection"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteDepotConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    authorizeDepotConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthorizeInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    syncDepotConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queued or already active. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listDepotPortfolios: {
        parameters: {
            query?: {
                /**
                 * @description The most portfolios of a page.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotPortfolioList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    linkDepotAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["DepotLinkInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    listAccounts: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Only accounts you manage through connections, including disabled accounts after removal.
                 * @example true
                 */
                connections?: boolean;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountCreateInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    setAccountEnabled: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * @description The desired state.
                     * @example true
                     */
                    enabled: boolean;
                    /**
                     * Format: uuid
                     * @description The current bank or depot connection.
                     * @example 01970000-0000-7000-8000-000000000001
                     */
                    connection_id?: string;
                };
            };
        };
        responses: {
            /** @description The requested state is set. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAccount: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteAccount: {
        parameters: {
            query?: never;
            header?: {
                /**
                 * @description Return the document set from the deletion warning. Required when files would be deleted. Refresh the warning on conflict.
                 * @example 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
                 */
                "X-Document-Set"?: string;
            };
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listAccountPositions: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotPositionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    assignAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssignmentInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
        };
    };
    setAccountBalance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BalanceInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    uploadAccountPicture: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["AccountPictureInput"];
            };
        };
        responses: {
            /** @description The account. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    deleteAccountPicture: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAccountPictureContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the picture.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The picture. */
            200: {
                headers: {
                    /**
                     * @description The answer has a file name.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "image/png": string;
                    "image/jpeg": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    uploadHouseholdPersonPicture: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the entry.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["AccountPictureInput"];
            };
        };
        responses: {
            /** @description Picture saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    deleteHouseholdPersonPicture: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the entry.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getHouseholdPersonPictureContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the picture.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The picture. */
            200: {
                headers: {
                    /**
                     * @description The answer has a file name.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "image/png": string;
                    "image/jpeg": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getInterestTaxSettings: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InterestTaxSettings"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    putInterestTaxSettings: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InterestTaxSettings"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InterestTaxSettings"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAccountInterest: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountInterest"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createInterestTerm: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InterestTermInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountInterest"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateInterestTerm: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The interest term.
                 * @example 01970000-0000-7000-8000-000000000002
                 */
                term_id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InterestTermInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountInterest"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteInterestTerm: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The interest term.
                 * @example 01970000-0000-7000-8000-000000000002
                 */
                term_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    previewImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["ImportPreviewInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listImports: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["ImportInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    undoImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The import.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                import_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listOpenPurchases: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OpenPurchaseList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listRepaymentSuggestions: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RepaymentProposalList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listRepaymentSettings: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RepaymentSettingList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    setRepaymentRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The recipient and expected payer, or null to remove the rule. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentRule"];
            };
        };
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    previewRepaymentRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The recipient and area to check before applying the rule. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentRule"];
            };
        };
        responses: {
            /** @description The number of matching purchases. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RepaymentPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    setRepaymentPayer: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The identity from repayment settings and the choice for future payments. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentPayer"];
            };
        };
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    confirmRepayment: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The complete proposal shown for review. Changes require a new review. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentProposal"];
            };
        };
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    allocateRepayment: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The incoming booking and the amounts assigned to each purchase. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentInput"];
            };
        };
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    undoRepayment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    setRepaymentExpectation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        /** @description The purchase area and the expected payer, or null to clear the expectation. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepaymentExpectationInput"];
            };
        };
        responses: {
            /** @description The change was saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listTransactions: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description Booked on this day or later.
                 * @example 2026-01-01
                 */
                from?: string;
                /**
                 * @description Booked on this day or earlier.
                 * @example 2026-01-31
                 */
                to?: string;
                /**
                 * @description Text in the counterparty or the purpose.
                 * @example bakery
                 */
                q?: string;
                /**
                 * @description Only this category. A main category includes its subcategories.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                category_id?: string;
                /**
                 * @description Only transactions without a category. Not together with category_id.
                 * @example true
                 */
                unsorted?: boolean;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionCreateInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listPendingTransactions: {
        parameters: {
            query?: {
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description Dated on this day or later.
                 * @example 2026-01-01
                 */
                from?: string;
                /**
                 * @description Dated on this day or earlier.
                 * @example 2026-01-31
                 */
                to?: string;
                /**
                 * @description Text in the counterparty or the purpose.
                 * @example bakery
                 */
                q?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PendingTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    getPendingTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PendingTransaction"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getPaymentOptions: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PaymentOptions"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    setPaymentChoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PaymentChoice"];
            };
        };
        responses: {
            /** @description Payment choice stored. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listRecurringPayments: {
        parameters: {
            query?: {
                /** @description Maximum page size. */
                limit?: number;
                /** @description Cursor returned by the previous page. */
                cursor?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getTransaction: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getCategoryReview: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Up to five categories per space. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "category_ids": [
                     *         "01970000-0000-7000-8000-000000000001"
                     *       ]
                     *     }
                     */
                    "application/json": {
                        category_ids: string[];
                    };
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    acknowledgeCategoryReview: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The offer is closed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    listCategories: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createCategory: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Category"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteCategory: {
        parameters: {
            query?: {
                /**
                 * @description The category that takes over.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                replacement_id?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Category"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listCategoryRules: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRuleList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRuleInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRule"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    previewCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRulePreviewInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRulePreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRuleInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRule"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    setTransactionCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionCategoryInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    resetTransactionCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAiStatus: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiStatus"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    setAiEnabled: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AiSpaceInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiSpace"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    saveAiModel: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AiDraft"];
            };
        };
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiSpace"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    removeAiModel: {
        parameters: {
            query: {
                /**
                 * @description The disclosure revision seen before removing the model.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                revision: string;
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiSpace"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    testAiModel: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AiDraft"];
            };
        };
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiDiagnostic"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    confirmAiModel: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AiConfirmation"];
            };
        };
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiSpace"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getSorting: {
        parameters: {
            query?: {
                /** @description List groups in this section. Omit for totals only. */
                section?: "unsorted" | "suggested" | "recent" | "runs" | "proposals";
                /** @description List the members of this group, proposal or run. */
                reference?: string;
                /** @description Continue from the previous page. */
                cursor?: string;
                /** @description Maximum number of groups or transactions. */
                limit?: number;
                /** @description Exclusive start of the displayed interval. */
                since?: string;
                /** @description Inclusive end of the displayed interval. */
                through?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The current page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SortingPage"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    reviewSorting: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SortingAction"];
            };
        };
        responses: {
            /** @description Saved. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    undoSorting: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * @description Required for a full run. Use the reviewed group version.
                     * @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
                     */
                    version?: string;
                    /**
                     * Format: uuid
                     * @description The original run.
                     * @example 01970000-0000-7000-8000-000000000001
                     */
                    run_id: string;
                    /**
                     * Format: uuid
                     * @description Only undo this transaction.
                     * @example 01970000-0000-7000-8000-000000000002
                     */
                    transaction_id?: string;
                };
            };
        };
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    dismissCategorySuggestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAccountArrangements: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountArrangements"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    setAccountArrangements: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountArrangements"];
            };
        };
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountArrangements"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getHouseholdCounting: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["HouseholdCountingPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    setHouseholdCounting: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdCounting"];
            };
        };
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getOverviewSettings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OverviewSettings"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    setOverviewSettings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["OverviewSettings"];
            };
        };
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getRecurring: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Personal shares or the full household.
                 * @example person
                 */
                view?: "person" | "household";
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description A category UUID or unsorted.
                 * @example unsorted
                 */
                category?: string;
                /**
                 * @description Restrict rows to costs or receipts. Confirmed figures include both.
                 * @example cost
                 */
                direction?: "cost" | "income";
                /**
                 * @description Page order spans schedules within each direction. Defaults to grouped.
                 * @example page
                 */
                layout?: "grouped" | "page";
                /**
                 * @description Order within each group. Ties use the identifier.
                 * @example amount
                 */
                sort?: "amount" | "name" | "next" | "category";
                /**
                 * @description Sort direction.
                 * @example asc
                 */
                order?: "asc" | "desc";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecurringReport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportRecurring: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Personal shares or the full household.
                 * @example person
                 */
                view?: "person" | "household";
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description A category UUID or unsorted.
                 * @example unsorted
                 */
                category?: string;
                /**
                 * @description Restrict rows to costs or receipts. Confirmed figures include both.
                 * @example cost
                 */
                direction?: "cost" | "income";
                /**
                 * @description Page order spans schedules within each direction. Defaults to grouped.
                 * @example page
                 */
                layout?: "grouped" | "page";
                /**
                 * @description Order within each group. Ties use the identifier.
                 * @example amount
                 */
                sort?: "amount" | "name" | "next" | "category";
                /**
                 * @description Sort direction.
                 * @example asc
                 */
                order?: "asc" | "desc";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    /**
                     * @description File name.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createIncome: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "name": "Salary",
                 *       "account_id": "01970000-0000-7000-8000-000000000001",
                 *       "counterparty_name": "Employer",
                 *       "counterparty_iban": "",
                 *       "interval": "monthly",
                 *       "currency": "EUR",
                 *       "amount": "1000.00",
                 *       "next_due_on": "2026-06-25",
                 *       "starts_on": "2026-06-01",
                 *       "amount_changes": [
                 *         {
                 *           "effective_on": "2026-07-01",
                 *           "amount": "2000.00"
                 *         }
                 *       ]
                 *     }
                 */
                "application/json": components["schemas"]["IncomeInput"];
            };
        };
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateIncome: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "name": "Salary",
                 *       "account_id": "01970000-0000-7000-8000-000000000001",
                 *       "counterparty_name": "Employer",
                 *       "counterparty_iban": "",
                 *       "interval": "monthly",
                 *       "currency": "EUR",
                 *       "amount": "1000.00",
                 *       "next_due_on": "2026-06-25",
                 *       "starts_on": "2026-06-01",
                 *       "amount_changes": [
                 *         {
                 *           "effective_on": "2026-07-01",
                 *           "amount": "2000.00"
                 *         }
                 *       ]
                 *     }
                 */
                "application/json": components["schemas"]["IncomeInput"];
            };
        };
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteIncome: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    dismissIncome: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    restoreIncome: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getOverview: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
                /**
                 * @description Month of the booked figures, including the first and last day. Defaults to the running period.
                 * @example 2026-12
                 */
                month?: string;
                /**
                 * @description Personal shares by default, or full household amounts.
                 * @example person
                 */
                view?: components["schemas"]["StatisticsView"];
                /**
                 * @description Only bookings on this visible account. Omit for all accounts in the view.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The remainder and its signed lines. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyOverview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listContracts: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createContract: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContractInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Contract"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateContract: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContractInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Contract"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteContract: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listContractDocuments: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id of the contract.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractDocumentList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    uploadContractDocument: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the contract.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["ContractDocumentInput"];
            };
        };
        responses: {
            /** @description The document. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractDocument"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    deleteContractDocument: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the document.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getContractDocumentContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the document.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The file. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                    "image/jpeg": string;
                    "image/png": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    countContractDocuments: {
        parameters: {
            query?: {
                /**
                 * @description A contract the person sees.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                contract_id?: string;
                /**
                 * @description An account the person manages.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractDocumentCount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listContractSuggestions: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractSuggestionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    rejectContractSuggestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listContractRejections: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractRejectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    deleteContractRejection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getContractSummary: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description person: the own contracts and the own part of the household ones. household: the household contracts in full.
                 * @example person
                 */
                scope: components["schemas"]["ContractScope"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractSummary"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listGoals: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GoalList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createGoal: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["GoalInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Goal"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["GoalUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Goal"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listProjects: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createProject: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getProject: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectDetail"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    closeProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    reopenProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listProjectTransactions: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    addProjectTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id of the transaction.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                transaction_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeProjectTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id of the transaction.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                transaction_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    addSelectionToProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectSelection"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectSelectionResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeSelectionFromProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectSelection"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectSelectionResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getForecast: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description person: the own accounts and the own part of the household ones. household: the household accounts in full.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Forecast"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportAccounts: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportTransactions: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportData: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataExport"];
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listTaxKinds: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxKindList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createTaxKind: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TaxKindInput"];
            };
        };
        responses: {
            /** @description The kind. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxKind"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteTaxKind: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the kind.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateTaxKind: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the kind.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TaxKindInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxKind"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listTaxYears: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxYearList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    listTaxMarks: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description The year the marks count for.
                 * @example 2026
                 */
                year: number;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxMarkList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createTaxMark: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TaxMarkInput"];
            };
        };
        responses: {
            /** @description The mark. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxMark"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getTaxMark: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the mark.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxMark"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteTaxMark: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the mark.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateTaxMark: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the mark.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TaxMarkUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxMark"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    uploadTaxReceipt: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the mark.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["TaxReceiptInput"];
            };
        };
        responses: {
            /** @description The receipt. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxReceipt"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    deleteTaxReceipt: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the receipt.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getTaxReceiptContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the receipt.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The file. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                    "image/jpeg": string;
                    "image/png": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    countTaxMarks: {
        parameters: {
            query?: {
                /**
                 * @description An account the person manages.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description An import of an account the person manages.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                import_id?: string;
                /**
                 * @description A transaction of an account the person manages.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                transaction_id?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxMarkCount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getFileStorage: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FileStorage"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    exportTaxYear: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path: {
                /**
                 * @description The year the marks count for.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The file. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/zip": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getPushConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushConfig"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    createPushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PushSubscriptionInput"];
            };
        };
        responses: {
            /** @description Stored. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSubscription"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    deletePushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getPushSettings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The settings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSettings"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    updatePushSettings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PushSettingsInput"];
            };
        };
        responses: {
            /** @description The settings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSettings"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    finishSignIn: {
        parameters: {
            query?: {
                /**
                 * @description The value the start sent.
                 * @example k3n9
                 */
                state?: string;
                /**
                 * @description The one-time code.
                 * @example 9d1f
                 */
                code?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app, also when the sign-in failed. */
            303: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getProfile: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.org",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["AuthProfile"];
                };
            };
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    setDisplayName: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "display_name": "Ada"
                 *     }
                 */
                "application/json": {
                    display_name: string | null;
                };
            };
        };
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.org",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["AuthProfile"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    putPicture: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "image/jpeg": string;
                "image/png": string;
                "image/webp": string;
            };
        };
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.org",
                     *       "display_name": "Ada",
                     *       "picture_version": "01945000-1234-7001-8000-012345678902"
                     *     }
                     */
                    "application/json": components["schemas"]["AuthProfile"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    deletePicture: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.org",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["AuthProfile"];
                };
            };
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    getPicture: {
        parameters: {
            query?: never;
            header?: {
                /**
                 * @description Revalidate a cached version.
                 * @example "01945000-1234-7000-8000-012345678901"
                 */
                "If-None-Match"?: string;
            };
            path: {
                /**
                 * @description Value returned by the profile.
                 * @example 01945000-1234-7000-8000-012345678901
                 */
                account_id: string;
                /**
                 * @description Value returned by the profile.
                 * @example 01945000-1234-7000-8000-012345678901
                 */
                picture_version: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current JPEG with nosniff. */
            200: {
                headers: {
                    "X-Content-Type-Options"?: string;
                    /** @description Quoted picture version */
                    ETag?: string;
                    "Cache-Control"?: string;
                    Vary?: string;
                    [name: string]: unknown;
                };
                content: {
                    "image/jpeg": string;
                };
            };
            /** @description Authorized cached version still current. */
            304: {
                headers: {
                    "X-Content-Type-Options"?: string;
                    /** @description Quoted picture version */
                    ETag?: string;
                    "Cache-Control"?: string;
                    Vary?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    signInMethods: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Show available sign-in methods. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "password": false,
                     *       "passkey": false,
                     *       "signup": false,
                     *       "signup_mode": "closed",
                     *       "password_reset": false,
                     *       "email_sign_in": false,
                     *       "providers": [
                     *         {
                     *           "id": "work",
                     *           "display_name": "Work"
                     *         }
                     *       ]
                     *     }
                     */
                    "application/json": components["schemas"]["AuthOfferedMethods"];
                };
            };
            500: components["responses"]["AuthProblem"];
        };
    };
    accountSignInMethods: {
        parameters: {
            query?: {
                /**
                 * @description Maximum number of identities to return.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description Use the nonempty next_cursor from the previous page.
                 * @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
                 */
                cursor?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Inspect your sign-in methods. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "password_set": false,
                     *       "totp_enabled": true,
                     *       "recovery_codes_remaining": 8,
                     *       "identities": {
                     *         "items": [
                     *           {
                     *             "provider": {
                     *               "id": "work",
                     *               "display_name": "Work"
                     *             },
                     *             "subject": "person",
                     *             "email": "person@example.com",
                     *             "linked_at": "2026-01-01T00:00:00Z",
                     *             "removable": false
                     *           }
                     *         ],
                     *         "next_cursor": ""
                     *       }
                     *     }
                     */
                    "application/json": components["schemas"]["AuthAccountMethods"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    authDeleteAccount: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description Return the document set from the deletion warning. Required when files would be deleted. Refresh the warning on conflict.
                 * @example 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
                 */
                "X-Document-Set"?: string;
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply the current password or a deletion challenge and any required second factor. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthDeletionProof"];
            };
        };
        responses: {
            /** @description Account disabled and cleanup pending. */
            202: {
                headers: {
                    /** @description Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    beginDeletionPasskey: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Start a passkey assertion for deletion. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthRequestOptions"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    finishDeletionPasskey: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthAssertion"];
            };
        };
        responses: {
            /** @description Submit the challenge to DeleteAccount before expiry. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthChallenge"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    startDeletionOIDC: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthProviderChoice"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAuthorization"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    beginCredentialPasskey: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthCredentialIntent"];
            };
        };
        responses: {
            /** @description Start a passkey assertion for a credential change. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthRequestOptions"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    finishCredentialPasskey: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthAssertion"];
            };
        };
        responses: {
            /** @description Submit the challenge with the intended change before expiry. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthChallenge"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    startCredentialOIDC: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProvider"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAuthorization"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    regenerateRecoveryCodes: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Replace all codes for an active enrollment. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProof"];
            };
        };
        responses: {
            /** @description Save these codes now. They appear once. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthRecoveryCodes"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    unlinkOIDC: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Keep at least one usable sign-in method. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthUnlinkInput"];
            };
        };
        responses: {
            /** @description Identity removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    login: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Registered email and password. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthCredentials"];
            };
        };
        responses: {
            /** @description Signed in with fresh cookies. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAccount"];
                };
            };
            /** @description Complete within five minutes. No cookies are set. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthChallenge"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    currentAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current public identity. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAccount"];
                };
            };
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    logout: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Session revoked. */
            204: {
                headers: {
                    /** @description Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    changePassword: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description New password and optional proof. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthReplacement"];
            };
        };
        responses: {
            /** @description Password replaced and sessions revoked. */
            204: {
                headers: {
                    /** @description Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    completeLogin: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Spend one proof and the challenge together. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthCompletion"];
            };
        };
        responses: {
            /** @description Signed in with fresh cookies. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAccount"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    beginTOTP: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProof"];
            };
        };
        responses: {
            /** @description Confirm in this session within ten minutes. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthProvisioning"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    confirmTOTP: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Spend the first step and revoke other sessions. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthConfirmation"];
            };
        };
        responses: {
            /** @description Save these codes now. They appear once. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthRecoveryCodes"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    disableTOTP: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Retire the current factor. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProof"];
            };
        };
        responses: {
            /** @description Enrollment retired. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    beginRegistration: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProof"];
            };
        };
        responses: {
            /** @description Start passkey registration. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthCreationOptions"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    finishRegistration: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthAttestation"];
            };
        };
        responses: {
            /** @description Register a passkey. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthPasskey"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    beginPasskeyLogin: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Start discoverable sign-in. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthRequestOptions"];
                };
            };
            400: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    finishPasskeyLogin: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthAssertion"];
            };
        };
        responses: {
            /** @description Sign in with a passkey. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAccount"];
                };
            };
            /** @description Complete the challenge within five minutes. No session cookies. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthChallenge"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    listPasskeys: {
        parameters: {
            query?: {
                /**
                 * @description Maximum number of passkeys to return.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description Use the nonempty next_cursor from the previous page.
                 * @example AQID
                 */
                cursor?: components["schemas"]["AuthCredentialID"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description List your passkeys. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthPasskeys"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    removePasskey: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path: {
                /** @description Unpadded base64url credential ID. */
                credentialId: components["schemas"]["AuthCredentialID"];
            };
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["AuthCredentialProof"];
            };
        };
        responses: {
            /** @description Remove a passkey. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            404: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    startOIDC: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthProviderLogin"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAuthorization"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            410: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    startOIDCLink: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthLinkInput"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAuthorization"];
                };
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
        };
    };
    takeOIDCResult: {
        parameters: {
            query?: never;
            header: {
                /** @description Exact trusted HTTPS origin without a trailing slash. */
                Origin: components["parameters"]["AuthOrigin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description ID from this tab's start. */
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * Format: uuid
                     * @example 01942ae0-65ad-7111-8111-123456789abc
                     */
                    attempt_id: string;
                };
            };
        };
        responses: {
            /** @description Signed in or signed up. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthAccount"];
                };
            };
            /** @description Second factor required for login or proof for a pending action. Only credential includes operation. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthReturnChallenge"];
                };
            };
            /** @description Linked identity. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AuthProblem"];
            401: components["responses"]["AuthProblem"];
            403: components["responses"]["AuthProblem"];
            409: components["responses"]["AuthProblem"];
            410: components["responses"]["AuthProblem"];
            413: components["responses"]["AuthProblem"];
            415: components["responses"]["AuthProblem"];
            429: components["responses"]["AuthProblem"];
            500: components["responses"]["AuthProblem"];
            502: components["responses"]["AuthProblem"];
        };
    };
    finishBankConsent: {
        parameters: {
            query?: {
                /**
                 * @description The value the start sent.
                 * @example en-US.k3n9
                 */
                state?: string;
                /**
                 * @description The code of the bank.
                 * @example 9d1f
                 */
                code?: string;
                /**
                 * @description Set when the person refused.
                 * @example access_denied
                 */
                error?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    finishDepotConsent: {
        parameters: {
            query?: {
                /**
                 * @description The value the start sent.
                 * @example en-US.k3n9
                 */
                state?: string;
                /**
                 * @description The code of Parqet.
                 * @example 9d1f
                 */
                code?: string;
                /**
                 * @description Set when the person refused.
                 * @example access_denied
                 */
                error?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    streamEvents: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The stream. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example event: accounts
                     *     data: {}
                     */
                    "text/event-stream": string;
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    getRecipient: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description ISO 4217.
                 * @example EUR
                 */
                currency: string;
                /**
                 * @description What the transactions add up to.
                 * @example spending
                 */
                side: "income" | "spending" | "saved";
                /**
                 * @description The first month.
                 * @example 2026-01
                 */
                from: string;
                /**
                 * @description The last month, which is included.
                 * @example 2026-01
                 */
                to: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecipientReport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listRecipientGroups: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecipientGroups"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createRecipientGroup: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RecipientGroupInput"];
            };
        };
        responses: {
            /** @description The result. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecipientGroup"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateRecipientGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RecipientGroupInput"];
            };
        };
        responses: {
            /** @description The result. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecipientGroup"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteRecipientGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The identifier.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The result. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getStatistics: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description The chosen month. Defaults to the running period.
                 * @example 2026-01
                 */
                month?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Statistics"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getNetWorth: {
        parameters: {
            query: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
                /**
                 * @description Include history from the first record instead of the last thirteen months. Not together with period.
                 * @example true
                 */
                all?: boolean;
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description The chosen month. Defaults to the running period.
                 * @example 2026-01
                 */
                month?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NetWorth"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listStatisticsTransactions: {
        parameters: {
            query: {
                /**
                 * @description In EUR reporting, restrict spending to the selected budget. A matching currency takes precedence over the EUR budget for the same space, category and period.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                budget_id?: string;
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
                /**
                 * @description Only bookings on this visible account. Omit for all accounts in the view.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description ISO 4217.
                 * @example EUR
                 */
                currency: string;
                /**
                 * @description What the transactions add up to.
                 * @example spending
                 */
                figure: components["schemas"]["StatisticsFigure"];
                /**
                 * @description The first month.
                 * @example 2026-01
                 */
                from: string;
                /**
                 * @description The last month, which is included.
                 * @example 2026-01
                 */
                to: string;
                /**
                 * @description Only these categories. A main category includes its subcategories.
                 * @example [
                 *       "01970000-0000-7000-8000-000000000001"
                 *     ]
                 */
                category_id?: string[];
                /**
                 * @description Only transactions without a category. Not together with category_id.
                 * @example true
                 */
                unsorted?: boolean;
                /**
                 * @description Only this counterparty, without regard to case.
                 * @example Bakery
                 */
                counterparty?: string;
                /**
                 * @description Only the accounts of this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StatisticsTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listBudgets: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
                /**
                 * @description Only the budgets of this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BudgetList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createBudget: {
        parameters: {
            query?: {
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BudgetInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Budget"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateBudget: {
        parameters: {
            query?: {
                /** @description Count by the periods of the signed-in person: from salary to salary when they chose so, else calendar months. Months in the request and the answer are then the month names of these periods, and a month after the running period means the running one. Omit for calendar months. */
                period?: components["parameters"]["Period"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BudgetUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Budget"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteBudget: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listConversations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createConversation: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuestionInput"];
            };
        };
        responses: {
            /** @description The conversation with its first question, which is running. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    askQuestion: {
        parameters: {
            query?: {
                /** @description Request EUR valuations across all matching currencies. Omit for native amounts only. */
                reporting?: components["parameters"]["Reporting"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuestionInput"];
            };
        };
        responses: {
            /** @description The new question, which is running. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationQuestion"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
}
