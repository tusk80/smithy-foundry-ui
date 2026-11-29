// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {FixtureToken} from "./FixtureToken.sol";

/// @notice Test fixture: takes 5% of every buy and 10% of every sell for a tax wallet.
contract TaxToken is FixtureToken {
    address public constant TAX_WALLET = 0x000000000000000000000000000000000000Fee5;

    constructor(address factory, address wrapped) FixtureToken("Tax Token", "TAX", factory, wrapped) {}

    function _move(address from, address to, uint256 value) internal override {
        uint256 pct = _isBuy(from, to) ? 5 : _isSell(from, to) ? 10 : 0;
        uint256 tax = (value * pct) / 100;
        if (tax > 0) _send(from, TAX_WALLET, tax);
        _send(from, to, value - tax);
    }
}
