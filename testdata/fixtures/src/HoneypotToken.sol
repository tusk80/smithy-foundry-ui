// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {FixtureToken} from "./FixtureToken.sol";

/// @notice Test fixture: anyone can buy, nobody but the owner can sell.
contract HoneypotToken is FixtureToken {
    constructor(address factory, address wrapped) FixtureToken("Honeypot Token", "HONEY", factory, wrapped) {}

    function _move(address from, address to, uint256 value) internal override {
        require(!_isSell(from, to), "Transfers to the pool are paused");
        _send(from, to, value);
    }
}
