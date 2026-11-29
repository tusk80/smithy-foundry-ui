// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {FixtureToken} from "./FixtureToken.sol";

/// @notice Test fixture: an ordinary token with no tax and no owner levers.
contract CleanToken is FixtureToken {
    constructor(address factory, address wrapped) FixtureToken("Clean Token", "CLEAN", factory, wrapped) {}
}
